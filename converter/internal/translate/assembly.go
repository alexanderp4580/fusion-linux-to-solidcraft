package translate

import (
	"context"

	"fusionexport/converter/internal/timeline"
)

// assembly covers component steps. SolidCraft gets no components, so only a step that leaves the bodies alone can pass.
type assembly struct{ entity string }

func (a assembly) Entity() string { return a.entity }

func (a assembly) Translate(_ context.Context, w World, s timeline.Step) (Plan, error) {
	if !timeline.SameBodies(w.Recorded(), s.BodiesAfter) {
		return Plan{}, unsupported(s, "components are not rebuilt and this step adds, removes or moves bodies")
	}
	return Plan{Deferred: "component, joint or position is not rebuilt; the bodies do not change"}, nil
}
