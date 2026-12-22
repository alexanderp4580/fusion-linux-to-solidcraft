package translate

import (
	"context"
	"fmt"

	"fusionexport/converter/internal/timeline"
)

type scale struct{}

func (scale) Entity() string { return "ScaleFeature" }

func (scale) Translate(_ context.Context, _ World, s timeline.Step) (Plan, error) {
	sc, err := s.Scale()
	if err != nil {
		return Plan{}, err
	}
	if !sc.Uniform() {
		return Plan{}, unsupported(s, "non-uniform scale")
	}
	params := map[string]any{"bodies": sc.Bodies(), "factor": sc.Factor(), "origin": sc.Origin(), "name": s.Name}
	return single(fmt.Sprintf("scale %v by %s", sc.Bodies(), sc.Factor()), cmd("solid.scale", params)), nil
}
