package timeline

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"

	"fusionexport/converter/internal/geom"
)

const SchemaVersion = 27

var (
	ErrSchema       = errors.New("unsupported timeline schema")
	ErrMissingInput = errors.New("missing recorded input")
)

// FieldError names the step and the JSON field that failed to decode or validate.
type FieldError struct {
	Step   int
	Name   string
	Path   string
	Reason string
	Cause  error
}

func (e *FieldError) Error() string {
	return fmt.Sprintf("step %d %s: field %q: %s", e.Step, e.Name, e.Path, e.Reason)
}

func (e *FieldError) Unwrap() error { return e.Cause }

type Parameter struct {
	Name       string `json:"name"`
	Expression string `json:"expression"`
	Unit       string `json:"unit"`
	Comment    string `json:"comment"`
}

type Component struct {
	Name string `json:"name"`
}

type Design struct {
	Name           string      `json:"name"`
	Version        int         `json:"version"`
	Units          string      `json:"units"`
	Schema         int         `json:"schema"`
	Parameters     []Parameter `json:"parameters"`
	Components     []Component `json:"components"`
	MarkerPosition int         `json:"marker_position"`
	TimelineCount  int         `json:"timeline_count"`
	Steps          []Step      `json:"timeline"`
}

// Load reads and validates a schema 27 timeline file.
func Load(path string) (Design, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return Design{}, fmt.Errorf("read timeline: %w", err)
	}
	return Parse(raw)
}

func Parse(raw []byte) (Design, error) {
	raw, err := uniqueBodyNames(raw)
	if err != nil {
		return Design{}, err
	}
	var d Design
	if err := json.Unmarshal(raw, &d); err != nil {
		return Design{}, fmt.Errorf("decode timeline: %w", err)
	}
	if d.Schema != SchemaVersion {
		return Design{}, fmt.Errorf("%w: file has schema %d, this converter reads %d", ErrSchema, d.Schema, SchemaVersion)
	}
	if d.Units != "mm" {
		return Design{}, fmt.Errorf("%w: units are %q, only mm is supported", ErrSchema, d.Units)
	}
	if len(d.Steps) != d.TimelineCount {
		return Design{}, fmt.Errorf("%w: timeline_count is %d but the file holds %d steps", ErrSchema, d.TimelineCount, len(d.Steps))
	}
	for i, s := range d.Steps {
		if s.Index != i {
			return Design{}, fmt.Errorf("%w: step at position %d has index %d", ErrSchema, i, s.Index)
		}
	}
	return d, nil
}

// Active reports whether the step is part of the design Fusion shows: steps at or after the marker are rolled back.
func (d Design) Active(s Step) bool { return s.Index < d.MarkerPosition }

type Quantity struct {
	Expression string  `json:"expression"`
	ValueMM    float64 `json:"value_mm"`
}

type State struct {
	SolidBodies int        `json:"solid_bodies"`
	Volume      float64    `json:"volume_mm3"`
	Area        float64    `json:"area_mm2"`
	BBox        *geom.BBox `json:"bbox_mm"`
}

// Body is a recorded body after a step.
type Body struct {
	Name         string    `json:"name"`
	Component    string    `json:"component"`
	Solid        bool      `json:"solid"`
	Visible      bool      `json:"visible"`
	BBox         geom.BBox `json:"bbox_mm"`
	Faces        int       `json:"faces"`
	Volume       float64   `json:"volume_mm3"`
	Area         float64   `json:"area_mm2"`
	CenterOfMass geom.Vec3 `json:"center_of_mass"`
	Pick         geom.Vec3 `json:"pick"`
	LinkedSet    *int      `json:"linked_set"`
}

// Delta splits the recorded bodies after a step into names that are new and names whose recorded values changed.
func Delta(before, after []Body) (created, changed []string) {
	was := make(map[string]Body, len(before))
	for _, b := range before {
		was[b.Name] = b
	}
	for _, b := range after {
		old, existed := was[b.Name]
		switch {
		case !existed:
			created = append(created, b.Name)
		case differs(old, b):
			changed = append(changed, b.Name)
		}
	}
	return created, changed
}

// differs ignores measurement noise: two recordings of the same body agree far better than a real change moves its volume.
func differs(a, b Body) bool {
	const noise = 1e-6
	return a.Faces != b.Faces || math.Abs(a.Volume-b.Volume) > noise*(1+math.Abs(a.Volume)) ||
		math.Abs(a.Area-b.Area) > noise*(1+math.Abs(a.Area)) || a.BBox.MaxDiff(b.BBox) > noise
}

// SameBodies reports whether both lists hold the same bodies. Components can reuse a body name.
func SameBodies(a, b []Body) bool {
	if len(a) != len(b) {
		return false
	}
	used := make([]bool, len(b))
	for _, x := range a {
		i := 0
		for i < len(b) && (used[i] || x.Name != b[i].Name || differs(x, b[i]) || x.CenterOfMass.MaxDiff(b[i].CenterOfMass) > 1e-6) {
			i++
		}
		if i == len(b) {
			return false
		}
		used[i] = true
	}
	return true
}
