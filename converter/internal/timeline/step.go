package timeline

import (
	"encoding/json"
	"fmt"

	"fusionexport/converter/internal/geom"
)

type Step struct {
	Index           int
	Name            string
	Entity          string
	Suppressed      bool
	ParentComponent string
	State           State
	BodiesAfter     []Body
	LinkedSets      []int
	Touched         []Body
	Faces           []FaceRecord
	Raw             json.RawMessage
}

type stepJSON struct {
	Index           int               `json:"index"`
	Name            string            `json:"name"`
	Entity          string            `json:"entity"`
	Suppressed      bool              `json:"suppressed"`
	ParentComponent string            `json:"parent_component"`
	State           State             `json:"state"`
	BodiesAfter     []json.RawMessage `json:"bodies_after"`
	X               struct {
		Bodies []Body       `json:"bodies"`
		Faces  []FaceRecord `json:"faces"`
	} `json:"x"`
}

func (s *Step) UnmarshalJSON(raw []byte) error {
	var j stepJSON
	if err := json.Unmarshal(raw, &j); err != nil {
		return err
	}
	*s = Step{Index: j.Index, Name: j.Name, Entity: j.Entity, Suppressed: j.Suppressed,
		ParentComponent: j.ParentComponent, State: j.State, Touched: j.X.Bodies, Faces: j.X.Faces,
		Raw: append(json.RawMessage(nil), raw...)}
	for _, item := range j.BodiesAfter {
		var b Body
		if err := json.Unmarshal(item, &b); err != nil {
			return fmt.Errorf("step %d bodies_after: %w", j.Index, err)
		}
		switch {
		case b.LinkedSet != nil:
			s.LinkedSets = append(s.LinkedSets, *b.LinkedSet)
		case b.Name != "":
			s.BodiesAfter = append(s.BodiesAfter, b)
		}
	}
	return nil
}

// Decode reads the step's own JSON into v. Fields v does not name are ignored.
func (s Step) Decode(v any) error {
	if err := json.Unmarshal(s.Raw, v); err != nil {
		return &FieldError{Step: s.Index, Name: s.Name, Path: "$", Reason: err.Error(), Cause: err}
	}
	return nil
}

// Missing builds the error for a field the recording lacks.
func (s Step) Missing(path, why string) error {
	return &FieldError{Step: s.Index, Name: s.Name, Path: path, Reason: why, Cause: ErrMissingInput}
}

type SurfaceRecord struct {
	Type      string    `json:"type"`
	Origin    geom.Vec3 `json:"origin"`
	Normal    geom.Vec3 `json:"normal"`
	Axis      geom.Vec3 `json:"axis"`
	Radius    float64   `json:"radius_mm"`
	HalfAngle float64   `json:"half_angle_rad"`
}

func (r SurfaceRecord) Geom() geom.Surface {
	switch r.Type {
	case "Plane":
		return geom.Surface{Kind: geom.Plane, Origin: r.Origin, Axis: r.Normal}
	case "Cylinder":
		return geom.Surface{Kind: geom.Cylinder, Origin: r.Origin, Axis: r.Axis, Radius: r.Radius}
	case "Cone":
		toward, away := geom.ConeApexes(r.Origin, r.Axis, r.Radius, r.HalfAngle)
		return geom.Surface{Kind: geom.Cone, Origin: r.Origin, Axis: r.Axis, Radius: r.Radius, HalfAngle: r.HalfAngle,
			Apex: toward, ApexAlt: away, HasAlt: true}
	case "Sphere":
		return geom.Surface{Kind: geom.Sphere, Origin: r.Origin, Radius: r.Radius}
	case "Torus":
		return geom.Surface{Kind: geom.Torus, Origin: r.Origin, Axis: r.Axis, Radius: r.Radius}
	default:
		return geom.Surface{Kind: geom.Spline}
	}
}

// FaceRecord is one recorded face.
type FaceRecord struct {
	Surface SurfaceRecord `json:"surface"`
	Point   geom.Vec3     `json:"point"`
	Area    float64       `json:"area_mm2"`
	Body    string        `json:"body"`
	BBox    geom.BBox     `json:"bbox_mm"`
}
