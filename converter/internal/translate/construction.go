package translate

import (
	"context"

	"fusionexport/converter/internal/timeline"
)

// Construction planes and points change no body. Sketches already sit where Fusion's recorded transform puts them,
// so the geometry does not depend on these steps; their parametric links are not rebuilt yet.
type constructionPlane struct{}

func (constructionPlane) Entity() string { return "ConstructionPlane" }

func (constructionPlane) Translate(_ context.Context, _ World, _ timeline.Step) (Plan, error) {
	return Plan{Deferred: "construction plane is not rebuilt; dependent sketches use their recorded transform"}, nil
}

type constructionPoint struct{}

func (constructionPoint) Entity() string { return "ConstructionPoint" }

func (constructionPoint) Translate(_ context.Context, _ World, _ timeline.Step) (Plan, error) {
	return Plan{Deferred: "construction point is not rebuilt; its path is not recorded"}, nil
}
