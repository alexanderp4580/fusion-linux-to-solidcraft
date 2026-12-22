package translate

import (
	"slices"
	"testing"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/timeline"
)

func TestProjectedReferenceCurveIsFixedUnderTheIdSolidCraftGaveIt(t *testing.T) {
	record := timeline.SketchRecord{Name: "Sketch5",
		Curves:  []timeline.Curve{{Type: "line", Token: "edge", Reference: true, Start: &geom.Vec2{0, 0}, End: &geom.Vec2{10, 0}}},
		Sources: map[string]timeline.Source{"edge": {Kind: "BRepEdge", Body: "Body1", Point: &geom.Vec3{5, 0, 0}}},
	}
	plan, dynamic := dynamicPlan(timeline.Step{Name: "Sketch5"}, record)
	if !dynamic {
		t.Fatal("a projected curve needs a phased plan")
	}

	commands, _, _ := plan.Relations(map[string]string{"edge": "l9"}, map[string]string{}, nil)

	for _, c := range commands {
		if c.ID == "sketch.constraint.fix" {
			if ids, _ := c.Params["entities"].([]string); !slices.Equal(ids, []string{"l9"}) {
				t.Fatalf("fixed entities = %v, want [l9]", ids)
			}
			return
		}
	}
	t.Fatalf("no sketch.constraint.fix in %v", commands)
}

func fixedEntities(t *testing.T, record timeline.SketchRecord) []string {
	t.Helper()
	build := newSketchBuild(record)
	for i, c := range record.Curves {
		if err := build.curve(timeline.Step{Name: record.Name}, i, c); err != nil {
			t.Fatal(err)
		}
	}
	build.relations(record)
	var ids []string
	for _, c := range build.relationCmds {
		if c.ID == "sketch.constraint.fix" {
			got, _ := c.Params["entities"].([]string)
			ids = append(ids, got...)
		}
	}
	return ids
}

func TestCurveLockedByHandInFusionIsFixed(t *testing.T) {
	record := timeline.SketchRecord{Name: "Sketch1", Curves: []timeline.Curve{
		{Type: "line", Token: "locked", Fixed: true, Start: &geom.Vec2{0, 0}, End: &geom.Vec2{10, 0}},
		{Type: "line", Token: "loose", Start: &geom.Vec2{0, 5}, End: &geom.Vec2{10, 5}},
	}}

	if ids := fixedEntities(t, record); !slices.Equal(ids, []string{"f0"}) {
		t.Fatalf("fixed = %v, want [f0]", ids)
	}
}

func TestProjectedPointAndLockedLineEndAreFixed(t *testing.T) {
	record := timeline.SketchRecord{Name: "Sketch1",
		Curves: []timeline.Curve{{Type: "line", Token: "l", Start: &geom.Vec2{0, 1}, End: &geom.Vec2{10, 1}, PointTokens: map[string]string{"start": "a", "end": "b"}}},
		Points: []timeline.SketchPoint{
			{Token: "a", At: &geom.Vec2{0, 1}, Fixed: true},
			{Token: "b", At: &geom.Vec2{10, 1}},
			{Token: "c", At: &geom.Vec2{3, 4}, Linked: true},
		},
	}

	if ids := fixedEntities(t, record); !slices.Equal(ids, []string{"f0.start", "fp1"}) {
		t.Fatalf("fixed = %v, want [f0.start fp1]", ids)
	}
}

func TestDrawnLineIsJoinedToTheGeneratedPointItSharesInFusion(t *testing.T) {
	record := timeline.SketchRecord{Name: "Sketch1",
		Curves: []timeline.Curve{
			{Type: "line", Token: "edge", Reference: true, Start: &geom.Vec2{0, 0}, End: &geom.Vec2{10, 0}, PointTokens: map[string]string{"end": "corner"}},
			{Type: "line", Token: "drawn", Start: &geom.Vec2{10, 0}, End: &geom.Vec2{10, 5}, PointTokens: map[string]string{"start": "corner", "end": "top"}},
		},
		Sources: map[string]timeline.Source{"edge": {Kind: "BRepEdge", Body: "Body1", Point: &geom.Vec3{5, 0, 0}}},
	}
	plan, _ := dynamicPlan(timeline.Step{Name: "Sketch1"}, record)

	commands, _, _ := plan.Relations(map[string]string{"edge": "l9"}, map[string]string{"corner": "p2"}, nil)

	for _, c := range commands {
		if c.ID == "sketch.constraint.coincident" && c.Params["a"] == "f1.start" && c.Params["b"] == "p2" {
			return
		}
	}
	t.Fatalf("no coincident of f1.start and p2 in %v", commands)
}

func TestSplineInAFullyConstrainedSketchIsFixed(t *testing.T) {
	spline := timeline.Curve{Type: "fitted_spline", Token: "s", Nurbs: &timeline.Nurbs{Degree: 1, Knots: []float64{0, 0, 1, 1}, ControlPoints: [][3]float64{{0, 0}, {10, 0}}}}
	for _, full := range []bool{true, false} {
		record := timeline.SketchRecord{Name: "Sketch1", FullyConstrained: full, Curves: []timeline.Curve{spline}}

		ids := fixedEntities(t, record)

		if full != slices.Equal(ids, []string{"s1"}) {
			t.Fatalf("fully constrained %v: fixed = %v", full, ids)
		}
	}
}

func TestDrawnLineIsJoinedToTheSplineEndItSharesInFusion(t *testing.T) {
	record := timeline.SketchRecord{Name: "Sketch1", Curves: []timeline.Curve{
		{Type: "line", Token: "drawn", Start: &geom.Vec2{0, 0}, End: &geom.Vec2{10, 0}, PointTokens: map[string]string{"end": "corner"}},
		{Type: "fitted_spline", Token: "s", PointTokens: map[string]string{"start": "corner"}},
	}}
	build := newSketchBuild(record)
	build.curveID = map[string]string{"drawn": "f0", "s": "s1"}
	build.pointID = map[string]string{"corner": "p1"}

	build.joinToUnmerged(record)

	if len(build.relationCmds) != 1 || build.relationCmds[0].Params["a"] != "f0.end" || build.relationCmds[0].Params["b"] != "p1" {
		t.Fatalf("relations = %v, want f0.end coincident with p1", build.relationCmds)
	}
}
