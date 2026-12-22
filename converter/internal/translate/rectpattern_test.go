package translate

import (
	"context"
	"reflect"
	"testing"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/timeline"
)

func TestRectangularPatternRepeatsTheFeaturesOverTheRecordedExtents(t *testing.T) {
	step := timeline.Step{Name: "R-Pattern1", Entity: "RectangularPatternFeature", Raw: []byte(`{"x":{"inputs":{
		"inputEntities":{"items":[{"_":"object","type":"ExtrudeFeature","name":"Extrude2"}]}},
		"props":{"directionOne":{"v":[1,0,0]},"directionTwo":{"v":[0,-1,0]},"patternDistanceType":0,
		"quantityOne":{"expression":"4"},"distanceOne":{"expression":"24 mm"},"quantityTwo":{"expression":"1"},"distanceTwo":{"expression":"0 mm"}}}}`)}

	plan, err := rectangularPattern{}.Translate(context.Background(), nil, step)
	if err != nil {
		t.Fatal(err)
	}

	got := plan.Candidates[0].Commands[0]
	want := map[string]any{"features": []string{"Extrude2"}, "dir1": geom.Vec3{1, 0, 0}, "count1": "4", "extent1": "24 mm",
		"distance1": "count_extent", "name": "R-Pattern1"}
	if got.ID != "solid.pattern.rectangular" || !reflect.DeepEqual(got.Params, want) {
		t.Errorf("command = %s %v, want solid.pattern.rectangular %v", got.ID, got.Params, want)
	}
}
