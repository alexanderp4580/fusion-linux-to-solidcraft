package translate

import (
	"context"

	"fusionexport/converter/internal/timeline"
)

// A joint origin changes no body. The step is built from Fusion's recorded matrix, so its position is not measured by the gate.
type jointOrigin struct{}

func (jointOrigin) Entity() string { return "JointOrigin" }

func (jointOrigin) Translate(_ context.Context, _ World, s timeline.Step) (Plan, error) {
	j, err := s.JointOrigin()
	if err != nil {
		return Plan{}, err
	}
	origin, z, x := j.Frame()
	return single("joint origin from the recorded matrix", cmd("joint.origin", map[string]any{"name": s.Name, "point": origin[:], "z": z[:], "x": x[:]})), nil
}
