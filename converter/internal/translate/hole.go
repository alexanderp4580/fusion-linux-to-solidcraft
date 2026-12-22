package translate

import (
	"context"
	"fmt"

	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
)

type hole struct{}

func (hole) Entity() string { return "HoleFeature" }

const (
	holeSimple      = 0
	holeCounterbore = 1
	holeCountersink = 2
)

func (hole) Translate(_ context.Context, w World, s timeline.Step) (Plan, error) {
	h, err := s.Hole()
	if err != nil {
		return Plan{}, err
	}
	if h.ExtentType() != "DistanceExtentDefinition" {
		return Plan{}, unsupported(s, "hole extent "+h.ExtentType())
	}
	_, changed := timeline.Delta(w.Recorded(), s.BodiesAfter)
	if len(changed) == 0 {
		return Plan{}, unsupported(s, "a hole changed no recorded body")
	}
	var cmds []sc.Command
	for _, at := range h.Positions() {
		params := map[string]any{"position": at[:], "direction": dir(h), "diameter": h.Diameter(), "depth": h.Distance.Expression,
			"tip_angle": h.TipAngle(), "targets": changed, "name": s.Name}
		switch h.Type() {
		case holeSimple:
			params["type"] = "simple"
		case holeCounterbore:
			params["type"] = "counterbore"
			params["cb_diameter"] = h.CounterboreDiameter()
			params["cb_depth"] = h.CounterboreDepth()
			params["measure_from"] = "position"
		case holeCountersink:
			params["type"] = "countersink"
			params["cs_diameter"] = h.CountersinkDiameter()
			params["cs_angle"] = h.CountersinkAngle()
		default:
			return Plan{}, unsupported(s, fmt.Sprintf("hole type %d", h.Type()))
		}
		cmds = append(cmds, cmd("solid.hole", params))
	}
	return Plan{Candidates: []Candidate{{Label: fmt.Sprintf("hole at %d world positions", len(cmds)), Commands: cmds}}}, nil
}

func dir(h timeline.Hole) []float64 {
	d := h.Direction()
	return d[:]
}
