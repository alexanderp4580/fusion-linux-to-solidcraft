package translate

import (
	"context"

	"fusionexport/converter/internal/timeline"
)

type chamfer struct{}

func (chamfer) Entity() string { return "ChamferFeature" }

func (chamfer) Translate(ctx context.Context, w World, s timeline.Step) (Plan, error) {
	c, err := s.Chamfer()
	if err != nil {
		return Plan{}, err
	}
	var sets []blendSet
	for _, set := range c.EdgeSets {
		if set.Kind != "EqualDistanceChamferEdgeSet" || set.Distance == nil {
			return Plan{}, unsupported(s, "chamfer type "+set.Kind)
		}
		parts, err := pickEdges(ctx, w, s, set, set.Distance.Expression)
		if err != nil {
			return Plan{}, err
		}
		sets = append(sets, parts...)
	}
	return blend(ctx, w, s, blendOp{command: "solid.chamfer", verb: "chamfer", size: "distance"}, sets, c.TangentChain())
}
