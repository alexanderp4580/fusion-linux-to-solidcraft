package translate

import (
	"context"
	"reflect"
	"testing"

	"fusionexport/converter/internal/geom"

	"fusionexport/converter/internal/timeline"
)

type splitWorld struct {
	World
	sketch timeline.SketchRecord
}

func (w splitWorld) SketchRecord(string) (timeline.SketchRecord, bool) { return w.sketch, true }
func (splitWorld) SketchID(context.Context, string) (int, error)       { return 1, nil }
func (splitWorld) Recorded() []timeline.Body                           { return nil }
func (splitWorld) CurveID(_ string, index int) string {
	return []string{"f0", "l7"}[index]
}

func TestSplitNamesTheCurveTheSketchWasBuiltWith(t *testing.T) {
	step := timeline.Step{Name: "Split1", Entity: "SplitBodyFeature", Raw: []byte(`{"x":{"inputs":{
		"splitBodies":{"items":[{"body":{"name":"Body1"}}]},
		"splittingTool":{"_":"sketch_entity","token":"b","sketch":"Sketch3"}}}}`)}
	world := splitWorld{sketch: timeline.SketchRecord{Name: "Sketch3", Curves: []timeline.Curve{{Token: "a"}, {Token: "b"}}}}

	plan, err := split{}.Translate(context.Background(), world, step)
	if err != nil {
		t.Fatal(err)
	}
	for _, candidate := range plan.Candidates {
		if got := candidate.Commands[0].Params["line"]; got != "l7" {
			t.Errorf("%s: split line = %v, want l7", candidate.Label, got)
		}
	}
}

func splitByTool(t *testing.T, tool string) map[string]any {
	t.Helper()
	step := timeline.Step{Name: "Split1", Entity: "SplitBodyFeature", Raw: []byte(`{"x":{"inputs":{
		"splitBodies":{"items":[{"body":{"name":"Body1"}}]},"splittingTool":` + tool + `}}}`)}
	plan, err := split{}.Translate(context.Background(), splitWorld{}, step)
	if err != nil {
		t.Fatal(err)
	}
	return plan.Candidates[0].Commands[0].Params
}

func TestSplitByAConstructionPlanePassesTheRecordedPlane(t *testing.T) {
	got := splitByTool(t, `{"_":"construction_plane","origin":[16.9,0,-9],"normal":[1,0,0]}`)

	want := map[string]any{"origin": geom.Vec3{16.9, 0, -9}, "normal": geom.Vec3{1, 0, 0}}
	if !reflect.DeepEqual(got["plane"], want) || got["line"] != nil {
		t.Errorf("params = %v, want plane %v and no sketch line", got, want)
	}
}

func TestSplitByAFaceNamesTheFaceByBodyAndPoint(t *testing.T) {
	got := splitByTool(t, `{"_":"face","face":{"body":"Body3","point":[147,420,9]}}`)

	want := map[string]any{"body": "Body3", "point": geom.Vec3{147, 420, 9}}
	if !reflect.DeepEqual(got["tool"], want) || got["body"] != "Body1" {
		t.Errorf("params = %v, want tool %v on Body1", got, want)
	}
}

func TestASplitByAFaceFallsBackToTheFacesPlaneWhenTheFaceDoesNotCut(t *testing.T) {
	step := timeline.Step{Name: "Split1", Entity: "SplitBodyFeature", Raw: []byte(`{"x":{"inputs":{
		"splitBodies":{"items":[{"body":{"name":"Body1"}}]},
		"splittingTool":{"_":"face","face":{"body":"Body3","point":[1,0,0],"surface":{"type":"Plane"}}}}}}`)}

	plan, err := split{}.Translate(context.Background(), splitWorld{}, step)

	if err != nil {
		t.Fatal(err)
	}
	got := plan.Candidates[0].Commands[0].Retry
	if want := []map[string]any{{"tool_plane": true}}; !reflect.DeepEqual(got, want) {
		t.Errorf("retry = %v, want %v", got, want)
	}
}
