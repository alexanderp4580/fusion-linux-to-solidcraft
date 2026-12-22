// Package gate compares a step's recorded post-state with the built state. It is pure: callers supply both sides.
package gate

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
)

var ErrGate = errors.New("the built state differs from Fusion's recorded state")

// Tolerances are the limits of section 6 of the spec. A recorded value R allows a difference of Abs + Rel*|R|.
type Tolerances struct {
	VolumeAbs, VolumeRel float64
	AreaAbs, AreaRel     float64
	Center               float64
	Box                  float64
}

// Policy returns the limits the strict converter uses.
// Areas of bodies with spline faces come from numerical integration in both tools. Measured on a real part the two tools differ
// by up to 6.2e-9 of the area (step 29) while the volume differs by 2.5e-12 of the volume, so the area limit is 2e-8
// and the volume limit stays at 1e-9. The final Boolean difference against the STEP backup is the exact check.
func Policy() Tolerances {
	return Tolerances{VolumeAbs: 5e-7, VolumeRel: 1e-9, AreaAbs: 5e-7, AreaRel: 2e-8, Center: 1e-8, Box: 1e-6}
}

// StrictFaces is the per-face limit that identifies faces.
func StrictFaces() geom.AreaLimit { return geom.AreaLimit{Abs: 1e-5, Rel: 1e-7} }

// Functional returns the limits above which a printed part could differ from Fusion's in use. A step outside Policy and inside these
// is built and marked in the SolidCraft timeline. Measured differences it must hold: volume 2.4e-7 relative and centre 2.4e-6 mm
// (SolidCraft's measure of Fusion's STEP against Fusion's own record), recorded face areas of curved fillet faces up to 5e-4 relative
// (Fusion records spline-bounded and fillet faces less precisely). A deviation of 1e-5 mm in centre or box is far below print resolution.
func Functional() (Tolerances, geom.AreaLimit) {
	return Tolerances{VolumeAbs: 1e-3, VolumeRel: 1e-6, AreaAbs: 1e-3, AreaRel: 1e-6, Center: 1e-5, Box: 1e-5}, geom.AreaLimit{Abs: 2e-2, Rel: 1e-3}
}

// Inherit raises the limits by the measured excess of the diffs (with a margin), so that a later step is judged on what it adds.
func Inherit(t Tolerances, diffs []Diff) Tolerances {
	const margin = 1.5
	for _, d := range diffs {
		if d.Body == "(visible bodies)" || d.Limit == 0 {
			continue
		}
		extra := margin * math.Abs(d.Built-d.Recorded)
		switch {
		case d.Field == "volume_mm3":
			t.VolumeAbs = max(t.VolumeAbs, 0) + extra
		case d.Field == "area_mm2":
			t.AreaAbs += extra
		case strings.HasPrefix(d.Field, "center_of_mass"):
			t.Center = max(t.Center, d.Limit+extra)
		case strings.HasPrefix(d.Field, "bbox"):
			t.Box = max(t.Box, d.Limit+extra)
		}
	}
	return t
}

// Diff is one measured difference that exceeds its limit.
type Diff struct {
	Body     string  `json:"body"`
	Field    string  `json:"field"`
	Recorded float64 `json:"recorded"`
	Built    float64 `json:"built"`
	Limit    float64 `json:"limit"`
	Note     string  `json:"note,omitempty"`
}

func (d Diff) String() string {
	if d.Limit == 0 && d.Note != "" {
		return fmt.Sprintf("%s %s: %s", d.Body, d.Field, d.Note)
	}
	text := fmt.Sprintf("%s %s: recorded %.9g, built %.9g, difference %.3g, limit %.3g", d.Body, d.Field, d.Recorded, d.Built, math.Abs(d.Built-d.Recorded), d.Limit)
	if d.Note != "" {
		text += " (" + d.Note + ")"
	}
	return text
}

// Failure lists every difference of one step.
type Failure struct{ Diffs []Diff }

func (f *Failure) Error() string {
	lines := make([]string, len(f.Diffs))
	for i, d := range f.Diffs {
		lines[i] = d.String()
	}
	return "gate failed: " + strings.Join(lines, "; ")
}

func (f *Failure) Unwrap() error { return ErrGate }

// Bodies compares each recorded body with the measurement of the SolidCraft body it maps to.
// built is keyed by the Fusion body name.
func Bodies(t Tolerances, recorded []timeline.Body, built map[string]sc.Measurement) []Diff {
	var diffs []Diff
	for _, rec := range recorded {
		if !rec.Solid {
			continue
		}
		m, ok := built[rec.Name]
		if !ok {
			diffs = append(diffs, Diff{Body: rec.Name, Field: "present", Note: "no built body is mapped to this recorded body"})
			continue
		}
		diffs = append(diffs, body(t, rec, m)...)
	}
	return diffs
}

func body(t Tolerances, rec timeline.Body, m sc.Measurement) []Diff {
	var diffs []Diff
	if m.Faces != rec.Faces {
		diffs = append(diffs, Diff{Body: rec.Name, Field: "faces", Recorded: float64(rec.Faces), Built: float64(m.Faces)})
	}
	diffs = appendIf(diffs, rec.Name, "volume_mm3", m.Volume, rec.Volume, geom.Limit(rec.Volume, t.VolumeAbs, t.VolumeRel))
	diffs = appendIf(diffs, rec.Name, "area_mm2", m.Area, rec.Area, geom.Limit(rec.Area, t.AreaAbs, t.AreaRel))
	for axis, name := range [3]string{"x", "y", "z"} {
		diffs = appendIf(diffs, rec.Name, "center_of_mass."+name, m.CenterOfMass[axis], rec.CenterOfMass[axis], t.Center)
	}
	box := m.Box()
	for corner, cname := range [2]string{"min", "max"} {
		for axis, name := range [3]string{"x", "y", "z"} {
			diffs = appendIf(diffs, rec.Name, "bbox."+cname+"."+name, box[corner][axis], rec.BBox[corner][axis], t.Box)
		}
	}
	return diffs
}

func appendIf(diffs []Diff, bodyName, field string, built, recorded, limit float64) []Diff {
	if math.Abs(built-recorded) <= limit {
		return diffs
	}
	return append(diffs, Diff{Body: bodyName, Field: field, Recorded: recorded, Built: built, Limit: limit})
}

// Totals compares the step's recorded totals (visible bodies only) with the built visible bodies.
func Totals(t Tolerances, recorded timeline.State, visible []sc.Measurement) []Diff {
	var volume, area float64
	for _, m := range visible {
		volume += m.Volume
		area += m.Area
	}
	var diffs []Diff
	if len(visible) != recorded.SolidBodies {
		diffs = append(diffs, Diff{Body: "(visible bodies)", Field: "count", Recorded: float64(recorded.SolidBodies), Built: float64(len(visible))})
	}
	limit := geom.Limit(recorded.Volume, t.VolumeAbs*float64(max(1, recorded.SolidBodies)), t.VolumeRel)
	diffs = appendIf(diffs, "(visible bodies)", "volume_mm3", volume, recorded.Volume, limit)
	limit = geom.Limit(recorded.Area, t.AreaAbs*float64(max(1, recorded.SolidBodies)), t.AreaRel)
	return appendIf(diffs, "(visible bodies)", "area_mm2", area, recorded.Area, limit)
}

// Margins are the absolute differences of one body, for the debug log.
type Margins struct {
	Volume, Area, Center, Box float64
}

// MarginsOf measures how far a built body is from its record.
func MarginsOf(rec timeline.Body, m sc.Measurement) Margins {
	return Margins{
		Volume: math.Abs(m.Volume - rec.Volume),
		Area:   math.Abs(m.Area - rec.Area),
		Center: m.CenterOfMass.MaxDiff(rec.CenterOfMass),
		Box:    m.Box().MaxDiff(rec.BBox),
	}
}
