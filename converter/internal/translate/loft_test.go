package translate

import (
	"context"
	"reflect"
	"testing"

	"fusionexport/converter/internal/timeline"
)

func loftOf(t *testing.T, secondArea string) (Plan, error) {
	t.Helper()
	step := timeline.Step{Name: "Loft1", Entity: "LoftFeature", Raw: []byte(`{"operation":"0","x":{"props":{"loftSections":{"items":[
		{"entity":{"_":"profile","sketch":"Sketch3","area_mm2":20}},
		{"entity":{"_":"profile","sketch":"Sketch2","area_mm2":` + secondArea + `}}]}}}}`),
		BodiesAfter: []timeline.Body{{Name: "Body1", Solid: true, Volume: 30, Faces: 9}}}
	world := revolveWorld{recorded: []timeline.Body{{Name: "Body1", Solid: true, Volume: 10, Faces: 5}}}
	return loft{}.Translate(context.Background(), world, step)
}

func TestALoftRunsThroughTheRecordedSectionsInOrder(t *testing.T) {
	plan, err := loftOf(t, "10")
	if err != nil {
		t.Fatal(err)
	}

	got := plan.Candidates[0].Commands[0]
	want := map[string]any{"sections": []map[string]any{{"sketch": "Sketch3", "profiles": []int{1}}, {"sketch": "Sketch2", "profiles": []int{0}}},
		"operation": "join", "targets": []string{"Body1"}, "name": "Loft1"}
	if got.ID != "solid.loft" || !reflect.DeepEqual(got.Params, want) {
		t.Errorf("command = %s %v, want solid.loft %v", got.ID, got.Params, want)
	}
}

func TestALoftRefusesASectionNoRegionFits(t *testing.T) {
	if _, err := loftOf(t, "15"); err == nil {
		t.Fatal("a section without a region of its area must not be guessed")
	}
}
