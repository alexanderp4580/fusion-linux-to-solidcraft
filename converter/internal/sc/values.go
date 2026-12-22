// Package sc holds SolidCraft's vocabulary as plain values: commands, replies and measurements.
package sc

import (
	"encoding/json"
	"fmt"

	"fusionexport/converter/internal/geom"
)

// Command is one SolidCraft command with its parameters, as a script holds it.
type Command struct {
	ID     string         `json:"command"`
	Params map[string]any `json:"params"`
	// Retry lists parameter patches the runner tries in order when SolidCraft refuses the command.
	// The first patch that works replaces the parameters, so the saved script holds the command that worked.
	Retry []map[string]any `json:"-"`
	// Optional marks a command the step can do without: when SolidCraft refuses it, the runner skips it, keeps the rest and lists it.
	Optional bool `json:"-"`
	// SketchName names the sketch that the `sketch` id parameter points at; the id is resolved again before the save.
	SketchName string `json:"-"`
}

func (c Command) String() string {
	params, err := json.Marshal(c.Params)
	if err != nil {
		return c.ID + " <unprintable params>"
	}
	return c.ID + " " + string(params)
}

// CommandError is a command the engine refused. The design is unchanged.
type CommandError struct {
	Command string
	Message string
}

func (e *CommandError) Error() string { return fmt.Sprintf("%s refused: %s", e.Command, e.Message) }

// Reply is the part of a command's reply the runner uses.
type Reply struct {
	Feature       int      `json:"feature"`
	Name          string   `json:"name"`
	CreatedBodies []string `json:"created_bodies"`
	ChangedBodies []string `json:"changed_bodies"`
	RemovedBodies []string `json:"removed_bodies"`
	Milliseconds  float64  `json:"ms"`
	Created       struct {
		Curves []string `json:"curves"`
		Points []string `json:"points"`
	} `json:"created"`
	Raw json.RawMessage `json:"-"`
}

// Touched lists every body the command created, changed or removed.
func (r Reply) Touched() []string {
	out := make([]string, 0, len(r.CreatedBodies)+len(r.ChangedBodies)+len(r.RemovedBodies))
	out = append(out, r.CreatedBodies...)
	out = append(out, r.ChangedBodies...)
	return append(out, r.RemovedBodies...)
}

// Measurement is a body measured at full precision.
type Measurement struct {
	Name         string    `json:"name"`
	Volume       float64   `json:"volume_mm3"`
	Area         float64   `json:"area_mm2"`
	Faces        int       `json:"faces"`
	Closed       bool      `json:"closed"`
	CenterOfMass geom.Vec3 `json:"center_of_mass"`
	BBox         struct {
		Min geom.Vec3 `json:"min"`
		Max geom.Vec3 `json:"max"`
	} `json:"bbox"`
}

func (m Measurement) Box() geom.BBox { return geom.BBox{m.BBox.Min, m.BBox.Max} }

// Face is one face of a built body, as model.faces lists it.
type Face struct {
	Index       int       `json:"index"`
	Name        string    `json:"name"`
	Area        float64   `json:"area"`
	Centroid    geom.Vec3 `json:"centroid"`
	Point       geom.Vec3 `json:"point"`
	SurfaceType string    `json:"surface_type"`
	PlaneNormal geom.Vec3 `json:"plane_normal"`
	Cylinder    *struct {
		Axis   geom.Vec3 `json:"axis"`
		Origin geom.Vec3 `json:"origin"`
		Radius float64   `json:"radius"`
	} `json:"cylinder"`
	Cone *struct {
		Axis         geom.Vec3 `json:"axis"`
		Apex         geom.Vec3 `json:"apex"`
		HalfAngleDeg float64   `json:"half_angle_deg"`
	} `json:"cone"`
}

// Edge is one edge of a built body, as model.edges lists it.
type Edge struct {
	Index  int       `json:"index"`
	Name   string    `json:"name"`
	Start  geom.Vec3 `json:"start"`
	End    geom.Vec3 `json:"end"`
	Mid    geom.Vec3 `json:"mid"`
	Length float64   `json:"length"`
}

// Profile is one closed region of a sketch, as inspect_design lists it.
type Profile struct {
	Index    int       `json:"index"`
	Area     float64   `json:"area_mm2"`
	Centroid geom.Vec2 `json:"centroid_sketch"`
	Curves   []string  `json:"curves"`
	World    geom.Vec3 `json:"-"`
}

// EdgeGeometry is what measure reports for one edge: a circle has a centre, an axis and a radius.
type EdgeGeometry struct {
	Round  string    `json:"round"`
	Center geom.Vec3 `json:"center"`
	Axis   geom.Vec3 `json:"axis"`
	Radius float64   `json:"radius"`
	Length float64   `json:"length_mm"`
}
