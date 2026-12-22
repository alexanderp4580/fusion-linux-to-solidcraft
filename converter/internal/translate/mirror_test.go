package translate

import (
	"context"
	"reflect"
	"testing"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/timeline"
)

type recordedWorld struct {
	World
	bodies []timeline.Body
}

func (w recordedWorld) Recorded() []timeline.Body { return w.bodies }

func TestMirrorCopiesTheBodiesUnderFusionsNames(t *testing.T) {
	step := timeline.Step{Name: "Mirror1", Entity: "MirrorFeature", Raw: []byte(`{"x":{"inputs":{
		"inputEntities":{"items":[{"_":"body","body":{"name":"Body10"}},{"_":"body","body":{"name":"Body9"}}]}},
		"props":{"isCombine":false,"mirrorPlane":{"_":"construction_plane","origin":[0,48,0],"normal":[0,1,0]}}}}`),
		BodiesAfter: []timeline.Body{{Name: "Body9"}, {Name: "Body10"}, {Name: "Body12"}, {Name: "Body11"}}}
	world := recordedWorld{bodies: []timeline.Body{{Name: "Body9"}, {Name: "Body10"}}}

	plan, err := mirror{}.Translate(context.Background(), world, step)
	if err != nil {
		t.Fatal(err)
	}

	got := plan.Candidates[0].Commands[0]
	want := map[string]any{"bodies": []string{"Body9", "Body10"}, "body_names": []string{"Body11", "Body12"},
		"plane": map[string]any{"origin": geom.Vec3{0, 48, 0}, "normal": geom.Vec3{0, 1, 0}}, "combine": false, "name": "Mirror1"}
	if got.ID != "solid.mirror" || !reflect.DeepEqual(got.Params, want) {
		t.Errorf("command = %s %v, want solid.mirror %v", got.ID, got.Params, want)
	}
}
