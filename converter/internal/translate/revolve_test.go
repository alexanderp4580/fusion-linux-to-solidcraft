package translate

import (
	"context"
	"reflect"
	"testing"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
)

type revolveWorld struct {
	splitWorld
	recorded []timeline.Body
}

func (w revolveWorld) Recorded() []timeline.Body { return w.recorded }
func (revolveWorld) Profiles(context.Context, string) ([]sc.Profile, error) {
	return []sc.Profile{{Index: 0, Area: 10, Centroid: geom.Vec2{1, 2}}, {Index: 1, Area: 20, Centroid: geom.Vec2{3, 4}}}, nil
}

func revolveOf(t *testing.T, operation, axis, angle string) (Plan, error) {
	t.Helper()
	step := timeline.Step{Name: "Revolve1", Entity: "RevolveFeature", Raw: []byte(`{"operation":"` + operation + `",
		"profiles":[{"sketch":"Sketch1","centroid_model":[1,2,0],"area_mm2":10},{"sketch":"Sketch1","centroid_model":[3,4,0],"area_mm2":20}],
		"x":{"props":{"axis":` + axis + `,"extentDefinition":{"type":"AngleExtentDefinition","angle":{"expression":"` + angle + `"},"isSymmetric":false}}}}`),
		BodiesAfter: []timeline.Body{{Name: "Body1", Solid: true}}}
	world := revolveWorld{splitWorld: splitWorld{sketch: timeline.SketchRecord{Name: "Sketch1", Curves: []timeline.Curve{{Token: "a"}, {Token: "b"}}}}}
	return revolve{}.Translate(context.Background(), world, step)
}

func TestRevolveTurnsTheProfilesAroundTheSketchLine(t *testing.T) {
	plan, err := revolveOf(t, "3", `{"_":"sketch_entity","token":"b","sketch":"Sketch1"}`, "360.0 deg")
	if err != nil {
		t.Fatal(err)
	}

	got := plan.Candidates[0].Commands[0]
	want := map[string]any{"sketch": "Sketch1", "profiles": []int{1, 0}, "axis": "l7", "angle": "360.0 deg",
		"operation": "new", "body_name": "Body1", "touching": "one_body", "exact_regions": true, "name": "Revolve1"}
	if got.ID != "solid.revolve" || !reflect.DeepEqual(got.Params, want) {
		t.Errorf("command = %s %v, want solid.revolve %v", got.ID, got.Params, want)
	}
}

func TestRevolveAroundAConstructionAxisPassesOriginAndDirection(t *testing.T) {
	plan, err := revolveOf(t, "3", `{"_":"construction_axis","name":"Z","origin":[0,0,0],"direction":[0,0,1]}`, "360.0 deg")
	if err != nil {
		t.Fatal(err)
	}

	want := map[string]any{"origin": geom.Vec3{}, "dir": geom.Vec3{0, 0, 1}}
	if got := plan.Candidates[0].Commands[0].Params["axis"]; !reflect.DeepEqual(got, want) {
		t.Errorf("axis = %v, want %v", got, want)
	}
}

func TestRevolveRefusesAnAxisFromAnotherSketch(t *testing.T) {
	if _, err := revolveOf(t, "3", `{"_":"sketch_entity","token":"b","sketch":"Sketch2"}`, "360.0 deg"); err == nil {
		t.Fatal("the axis of another sketch must not be read as a line of the profile sketch")
	}
}
