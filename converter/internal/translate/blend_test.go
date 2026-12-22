package translate

import (
	"context"
	"reflect"
	"testing"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
)

type edgeWorld struct{ splitWorld }

func (edgeWorld) Edges(context.Context, string) ([]sc.Edge, error) {
	return []sc.Edge{
		{Index: 0, Name: "a|b", Start: geom.Vec3{0, 0, 0}, End: geom.Vec3{10, 0, 0}, Mid: geom.Vec3{5, 0, 0}, Length: 10},
		{Index: 1, Name: "c|d", Start: geom.Vec3{0, 0, 5}, End: geom.Vec3{20, 0, 5}, Mid: geom.Vec3{10, 0, 5}, Length: 20},
	}, nil
}

func TestChamferWithTwoEdgeSetsMakesOneFeaturePerSet(t *testing.T) {
	set := func(distance, x, z, length string) string {
		return `{"kind":"EqualDistanceChamferEdgeSet","distance":{"expression":"` + distance + `"},"edge_points":[[` + x + `,0,` + z + `]],
			"edge_refs":[{"point":[` + x + `,0,` + z + `],"length_mm":` + length + `,"curve":"Line3D","body":"Body1"}]}`
	}
	step := timeline.Step{Name: "Chamfer1", Entity: "ChamferFeature",
		Raw: []byte(`{"edge_sets":[` + set("1 mm", "5", "0", "10") + `,` + set("2 mm", "10", "5", "20") + `]}`)}

	plan, err := chamfer{}.Translate(context.Background(), edgeWorld{}, step)
	if err != nil {
		t.Fatal(err)
	}

	got := func(c sc.Command) []any { return []any{c.Params["name"], c.Params["distance"], c.Params["edges"]} }
	first, second := plan.Candidates[0].Commands[0], plan.Candidates[0].Commands[1]
	want := []any{"Chamfer1", "1 mm", []map[string]any{{"body": "Body1", "index": 0}}}
	if !reflect.DeepEqual(got(first), want) {
		t.Errorf("first = %v, want %v", got(first), want)
	}
	want = []any{"Chamfer1 (2)", "2 mm", []geom.Vec3{{10, 0, 5}}}
	if !reflect.DeepEqual(got(second), want) {
		t.Errorf("second = %v, want %v", got(second), want)
	}
	if len(plan.Candidates) != 2 || plan.Candidates[1].Commands[0].Params["distance"] != "2 mm" {
		t.Errorf("the other order of the sets must be a candidate too")
	}
}

func TestOneEdgeSetOverTwoBodiesMakesOneFeaturePerBody(t *testing.T) {
	ref := func(body string) string {
		return `{"point":[5,0,0],"length_mm":10,"curve":"Line3D","body":"` + body + `"}`
	}
	step := timeline.Step{Name: "Chamfer3", Entity: "ChamferFeature", Raw: []byte(`{"edge_sets":[{"kind":"EqualDistanceChamferEdgeSet",
		"distance":{"expression":"1 mm"},"edge_points":[[5,0,0],[5,0,0]],"edge_refs":[` + ref("Body1") + `,` + ref("Body2") + `]}]}`)}

	plan, err := chamfer{}.Translate(context.Background(), edgeWorld{}, step)
	if err != nil {
		t.Fatal(err)
	}

	commands := plan.Candidates[0].Commands
	if len(commands) != 2 || commands[0].Params["body"] != "Body1" || commands[1].Params["body"] != "Body2" ||
		commands[1].Params["name"] != "Chamfer3 (2)" {
		t.Errorf("commands = %v", commands)
	}
}
