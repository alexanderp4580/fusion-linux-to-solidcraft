package translate

import (
	"context"
	"reflect"
	"testing"

	"fusionexport/converter/internal/timeline"
)

func moveStep(raw string) timeline.Step {
	return timeline.Step{Name: "Move1", Entity: "MoveFeature", Raw: []byte(raw)}
}

func TestMoveAppliesFusionsMatrixInMillimetres(t *testing.T) {
	step := moveStep(`{"x":{"inputs":{"inputEntities":{"items":[{"_":"body","body":{"name":"Body1"}}]}},
		"props":{"definition":{"type":"MoveFeatureFreeMoveDefinition","transform":{"row_major_cm":
		[1,0,0,0.5, 0,0,1,19.5, 0,-1,0,-2, 0,0,0,1]}}}}}`)

	plan, err := move{}.Translate(context.Background(), nil, step)
	if err != nil {
		t.Fatal(err)
	}

	got := plan.Candidates[0].Commands[0]
	want := map[string]any{"bodies": []string{"Body1"}, "name": "Move1",
		"matrix": []float64{1, 0, 0, 5, 0, 0, 1, 195, 0, -1, 0, -20, 0, 0, 0, 1}}
	if got.ID != "solid.move" || !reflect.DeepEqual(got.Params, want) {
		t.Errorf("command = %s %v, want solid.move %v", got.ID, got.Params, want)
	}
}

func TestMoveRefusesASelectionThatIsNotOnlyBodies(t *testing.T) {
	step := moveStep(`{"x":{"inputs":{"inputEntities":{"items":[{"_":"face"}]}},
		"props":{"definition":{"transform":{"row_major_cm":[1,0,0,0,0,1,0,0,0,0,1,0,0,0,0,1]}}}}}`)

	if _, err := (move{}).Translate(context.Background(), nil, step); err == nil {
		t.Fatal("a face move must not be translated as a body move")
	}
}
