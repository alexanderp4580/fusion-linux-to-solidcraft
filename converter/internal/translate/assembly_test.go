package translate

import (
	"context"
	"testing"

	"fusionexport/converter/internal/geom"

	"fusionexport/converter/internal/timeline"
)

func TestAssemblyStepThatLeavesTheBodiesAloneIsDeferred(t *testing.T) {
	body := timeline.Body{Name: "Body1", Volume: 8}
	step := timeline.Step{Name: "Arm:1", Entity: "Occurrence", BodiesAfter: []timeline.Body{body}}

	plan, err := assembly{entity: "Occurrence"}.Translate(context.Background(), pathWorld{recorded: []timeline.Body{body}}, step)

	if err != nil || plan.Deferred == "" || len(plan.Candidates) != 0 {
		t.Errorf("plan = %+v, err = %v, want a deferred step", plan, err)
	}
}

func TestAssemblyStepThatMovesOrAddsABodyIsNotDeferred(t *testing.T) {
	before := []timeline.Body{{Name: "Body1", Volume: 8}}
	for _, after := range [][]timeline.Body{
		{{Name: "Body1", Volume: 8, CenterOfMass: geom.Vec3{5, 0, 0}}},
		{{Name: "Body1", Volume: 8}, {Name: "Body1", Volume: 8}},
		{},
	} {
		step := timeline.Step{Name: "Joint1", Entity: "Joint", BodiesAfter: after}

		if _, err := (assembly{entity: "Joint"}).Translate(context.Background(), pathWorld{recorded: before}, step); err == nil {
			t.Errorf("bodies %v: a changed model must not be deferred", after)
		}
	}
}

func TestMovingABodyToAnotherComponentIsAnAssemblyStep(t *testing.T) {
	if NewRegistry().byEntity["CutPasteBody"] != (assembly{entity: "CutPasteBody"}) {
		t.Error("CutPasteBody must pass only when the bodies do not change")
	}
}
