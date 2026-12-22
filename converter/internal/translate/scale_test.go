package translate

import (
	"context"
	"reflect"
	"testing"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/timeline"
)

func TestScaleAboutTheRecordedPointByTheRecordedFactor(t *testing.T) {
	step := timeline.Step{Name: "Scale1", Entity: "ScaleFeature", Raw: []byte(`{"x":{"inputs":{
		"inputEntities":{"items":[{"_":"body","body":{"name":"Body1"}}]},"point":{"_":"vertex","mm":[1,2,3]}},
		"props":{"isUniform":true,"scaleFactor":{"expression":"5.3"}}}}`)}

	plan, err := scale{}.Translate(context.Background(), nil, step)
	if err != nil {
		t.Fatal(err)
	}

	got := plan.Candidates[0].Commands[0]
	want := map[string]any{"bodies": []string{"Body1"}, "factor": "5.3", "origin": geom.Vec3{1, 2, 3}, "name": "Scale1"}
	if got.ID != "solid.scale" || !reflect.DeepEqual(got.Params, want) {
		t.Errorf("command = %s %v, want solid.scale %v", got.ID, got.Params, want)
	}
}
