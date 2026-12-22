package translate

import (
	"context"
	"reflect"
	"testing"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
)

type draftWorld struct{ splitWorld }

func (draftWorld) Faces(context.Context, string) ([]sc.Face, error) {
	return []sc.Face{{Index: 4, Area: 10, Centroid: geom.Vec3{36, 18, 3.5}, Point: geom.Vec3{36, 17, 3}, SurfaceType: "plane", PlaneNormal: geom.Vec3{-1, 0, 0}}}, nil
}

const draftedFace = `{"_":"face","face":{"point":[36,18,3.5],"area_mm2":10,"body":"Body1",
	"bbox_mm":[[36,16,2.5],[36,21,4.5]],"surface":{"type":"Plane","origin":[36,21,2.5],"normal":[-1,0,0]}}}`

func draftStep(faces string) timeline.Step {
	return timeline.Step{Name: "Draft1", Entity: "DraftFeature", Raw: []byte(`{"x":{"inputs":{
		"inputFaces":{"items":[` + faces + `]},
		"plane":{"_":"face","face":{"point":[24,18,2.5],"surface":{"type":"Plane","origin":[25,18,2.5],"normal":[0,0,1]}}}},
		"props":{"draftDefinition":{"type":"AngleExtentDefinition","angle":{"expression":"-15.0 deg"}}}}}`)}
}

func TestDraftTriesBothAngleSignsOnTheRecordedFaces(t *testing.T) {
	plan, err := draft{}.Translate(context.Background(), draftWorld{}, draftStep(draftedFace))
	if err != nil {
		t.Fatal(err)
	}

	if len(plan.Candidates) != 4 {
		t.Fatalf("candidates = %d, want 4", len(plan.Candidates))
	}
	got := plan.Candidates[0].Commands[0]
	want := map[string]any{"faces": [][]float64{{36, 17, 3}}, "angle": "-15.0 deg", "body": "Body1", "name": "Draft1",
		"neutral": map[string]any{"origin": geom.Vec3{25, 18, 2.5}, "normal": geom.Vec3{0, 0, 1}}}
	if got.ID != "solid.draft" || !reflect.DeepEqual(got.Params, want) {
		t.Errorf("command = %s %v, want solid.draft %v", got.ID, got.Params, want)
	}
	if other := plan.Candidates[1].Commands[0].Params["angle"]; other != "-(-15.0 deg)" {
		t.Errorf("second angle = %v", other)
	}
	if plan.Candidates[1].Lift || !plan.Candidates[2].Lift || !plan.Candidates[3].Lift {
		t.Error("the last two candidates must lift the blends off the drafted faces")
	}
}

func TestDraftRefusesFacesOfTwoBodies(t *testing.T) {
	faces := `{"_":"face","face":{"point":[1,1,1],"body":"Body1"}},{"_":"face","face":{"point":[2,2,2],"body":"Body2"}}`

	if _, err := (draft{}).Translate(context.Background(), nil, draftStep(faces)); err == nil {
		t.Fatal("solid.draft drafts the faces of one body only")
	}
}
