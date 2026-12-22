package translate

import (
	"context"
	"encoding/json"
	"slices"
	"testing"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/timeline"
)

func offsetRecord() timeline.SketchRecord {
	return timeline.SketchRecord{
		Name: "Front",
		Curves: []timeline.Curve{
			{Token: "parent", Type: "line", Start: &geom.Vec2{0, 0}, End: &geom.Vec2{10, 0}},
			{Token: "child", Type: "line", Start: &geom.Vec2{0, 2}, End: &geom.Vec2{10, 2}, PointTokens: map[string]string{"start": "a"}},
		},
		Constraints: []timeline.Constraint{{Type: "offset", Parents: []string{"parent"}, Children: []string{"child"}, Distance: &timeline.Expr{Expression: "gap"}}},
	}
}

func TestGeneratorCarriesItsCurvesDrawnAndLocked(t *testing.T) {
	plan, ok := dynamicPlan(timeline.Step{}, offsetRecord())
	if !ok || len(plan.Generators) != 1 || plan.Generators[0].Drawn == nil {
		t.Fatalf("plan = %+v", plan)
	}

	drawn := plan.Generators[0].Drawn
	if len(drawn.Commands) != 2 || drawn.Commands[0].ID != "sketch.line" || drawn.Commands[1].ID != "sketch.constraint.fix" {
		t.Fatalf("commands = %v", drawn.Commands)
	}
	if got, _ := drawn.Commands[1].Params["entities"].([]string); !slices.Equal(got, []string{"f1"}) {
		t.Errorf("locked = %v", got)
	}
	if drawn.Curves["child"] != "f1" || drawn.Points["a"] != "f1.start" {
		t.Errorf("curves = %v, points = %v", drawn.Curves, drawn.Points)
	}
}

func TestEveryCandidateOfAFullyConstrainedSketchAsksForTheLock(t *testing.T) {
	record := offsetRecord()
	record.FullyConstrained = true

	for _, c := range candidatesOf(t, record) {
		if c.Sketch == nil && c.LockSketch != "Front" {
			t.Errorf("%s: LockSketch = %q", c.Label, c.LockSketch)
		}
	}
}

func candidatesOf(t *testing.T, record timeline.SketchRecord) []Candidate {
	t.Helper()
	raw, err := json.Marshal(timeline.Sketch{Record: record})
	if err != nil {
		t.Fatal(err)
	}
	plan, err := sketch{}.Translate(context.Background(), nil, timeline.Step{Name: record.Name, Raw: raw})
	if err != nil {
		t.Fatal(err)
	}
	return plan.Candidates
}
