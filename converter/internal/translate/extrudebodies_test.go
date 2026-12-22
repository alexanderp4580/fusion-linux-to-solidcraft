package translate

import (
	"context"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
)

type bodiesWorld struct{ World }

func (bodiesWorld) Profiles(context.Context, string) ([]sc.Profile, error) {
	return []sc.Profile{
		{Index: 0, Area: 4, Centroid: geom.Vec2{1, 1}},
		{Index: 1, Area: 4, Centroid: geom.Vec2{3, 1}},
		{Index: 2, Area: 4, Centroid: geom.Vec2{11, 1}},
	}, nil
}
func (bodiesWorld) Recorded() []timeline.Body { return nil }
func (bodiesWorld) SketchRecord(string) (timeline.SketchRecord, bool) {
	return timeline.SketchRecord{Name: "S", Transform: [16]float64{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 1, 0, 0, 0, 1}}, true
}

func square(x float64) string {
	p := func(v float64) string { return strconv.FormatFloat(v, 'f', -1, 64) }
	return `{"sketch":"S","centroid_model":[` + p(x+1) + `,1,0],"area_mm2":4,"bbox_model":[[` + p(x) + `,0,0],[` + p(x+2) + `,2,0]]}`
}

func newBodiesStep(profiles []string, bodies ...timeline.Body) timeline.Step {
	return timeline.Step{Name: "Extrude2", Entity: "ExtrudeFeature", BodiesAfter: bodies,
		Raw: []byte(`{"operation":"3","extent_type":"0","extent_definition":"DistanceExtentDefinition",
		"start_definition":"ProfilePlaneStartDefinition","distance":{"expression":"-3 mm","value_mm":-3},
		"profile_count":` + strconv.Itoa(len(profiles)) + `,"profiles":[` + strings.Join(profiles, ",") + `]}`)}
}

func prism(name string, fromX, toX float64) timeline.Body {
	return timeline.Body{Name: name, Solid: true, Volume: (toX - fromX) * 6, BBox: geom.BBox{{fromX, 0, 7}, {toX, 2, 10}}}
}

func TestExtrudeNamesEachNewBodyAfterItsProfile(t *testing.T) {
	step := newBodiesStep([]string{square(10), square(0)}, prism("Body2", 0, 2), prism("Body3", 10, 12))

	plan, err := extrude{}.Translate(context.Background(), bodiesWorld{}, step)
	if err != nil {
		t.Fatal(err)
	}

	cmds := plan.Candidates[0].Commands
	if len(cmds) != 1 {
		t.Fatalf("commands = %d, want 1", len(cmds))
	}
	got := cmds[0].Params
	if !reflect.DeepEqual(got["profiles"], []int{2, 0}) || !reflect.DeepEqual(got["body_names"], []string{"Body3", "Body2"}) || got["touching"] != "separate" {
		t.Errorf("params = %v", got)
	}
}

func TestExtrudeMakesOneFeaturePerBodyWhenProfilesShareABody(t *testing.T) {
	step := newBodiesStep([]string{square(0), square(2), square(10)}, prism("Body2", 0, 4), prism("Body3", 10, 12))

	plan, err := extrude{}.Translate(context.Background(), bodiesWorld{}, step)
	if err != nil {
		t.Fatal(err)
	}

	var got []any
	for _, c := range plan.Candidates[0].Commands {
		got = append(got, c.Params["name"], c.Params["body_name"], c.Params["profiles"], c.Params["touching"])
	}
	want := []any{"Extrude2", "Body2", []int{1, 0}, "one_body", "Extrude2 (2)", "Body3", []int{2}, "one_body"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("commands = %v, want %v", got, want)
	}
}

func TestExtrudeRefusesBodiesThatNoProfileGroupExplains(t *testing.T) {
	step := newBodiesStep([]string{square(0), square(10)}, prism("Body2", 0, 2), prism("Body3", 20, 22))

	if _, err := (extrude{}).Translate(context.Background(), bodiesWorld{}, step); err == nil {
		t.Fatal("a body that no profile reaches must not be named")
	}
}

func TestExtrudeNamesBodiesWhoseSplineBoxesAreLoose(t *testing.T) {
	bodies := []timeline.Body{prism("Body2", 0.4, 2), prism("Body3", 10, 11.6)}
	bodies[0].Volume, bodies[1].Volume = 12, 12
	step := newBodiesStep([]string{square(0), square(10)}, bodies...)

	if _, err := (extrude{}).Translate(context.Background(), bodiesWorld{}, step); err != nil {
		t.Fatal(err)
	}
}
