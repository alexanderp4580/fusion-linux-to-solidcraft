package translate

import (
	"context"
	"reflect"
	"testing"

	"fusionexport/converter/internal/timeline"
)

type pathWorld struct {
	splitWorld
	recorded []timeline.Body
}

func (w pathWorld) Recorded() []timeline.Body { return w.recorded }

func TestPathPatternSkipsTheInstancesFusionLeftOut(t *testing.T) {
	step := timeline.Step{Name: "PathPattern1", Entity: "PathPatternFeature", Raw: []byte(`{"x":{"inputs":{
		"inputEntities":{"items":[{"_":"body","body":{"name":"Body1"}}]}},
		"props":{"quantity":{"expression":"5"},"distance":{"expression":"40 mm"},"startPoint":0.25,"patternDistanceType":0,
		"path":{"items":[{"entity":{"token":"b","sketch":"Outline"}},{"entity":{"token":"a","sketch":"Outline"}}]}}}}`),
		BodiesAfter: []timeline.Body{{Name: "Body1"}, {Name: "Body5"}, {Name: "Body2"}, {Name: "Body3"}}}
	world := pathWorld{recorded: []timeline.Body{{Name: "Body1"}},
		splitWorld: splitWorld{sketch: timeline.SketchRecord{Name: "Outline", Curves: []timeline.Curve{{Token: "a"}, {Token: "b"}}}}}

	plan, err := pathPattern{}.Translate(context.Background(), world, step)
	if err != nil {
		t.Fatal(err)
	}

	got := plan.Candidates[0].Commands[0]
	want := map[string]any{"bodies": []string{"Body1"}, "body_names": []string{"Body2", "Body3", "Body4", "Body5"}, "skip": []int{4},
		"count": "5", "distance": "40 mm", "path_sketch": "Outline", "path": []string{"l7", "f0"},
		"start_fraction": 0.25, "flip": false, "name": "PathPattern1"}
	if got.ID != "solid.pattern.path" || !reflect.DeepEqual(got.Params, want) {
		t.Errorf("command = %s %v, want solid.pattern.path %v", got.ID, got.Params, want)
	}
	if len(plan.Candidates) != 4 {
		t.Errorf("candidates = %d, want 4 readings of the start point", len(plan.Candidates))
	}
}
