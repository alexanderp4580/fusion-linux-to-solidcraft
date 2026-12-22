package translate

import (
	"context"

	"fusionexport/converter/internal/timeline"
)

type fillet struct{}

func (fillet) Entity() string { return "FilletFeature" }

func (fillet) Translate(ctx context.Context, w World, s timeline.Step) (Plan, error) {
	f, err := s.Fillet()
	if err != nil {
		return Plan{}, err
	}
	var sets []blendSet
	for _, set := range f.EdgeSets {
		if set.Kind != "ConstantRadiusFilletEdgeSet" || set.Radius == nil {
			return Plan{}, unsupported(s, "fillet type "+set.Kind)
		}
		parts, err := pickEdges(ctx, w, s, set, set.Radius.Expression)
		if err != nil {
			return Plan{}, err
		}
		sets = append(sets, parts...)
	}
	return blend(ctx, w, s, blendOp{command: "solid.fillet", verb: "fillet", size: "radius"}, sets, f.TangentChain())
}
