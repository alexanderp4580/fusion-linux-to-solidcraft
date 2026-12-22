package translate

import (
	"fmt"
	"slices"
	"testing"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/timeline"
)

func midpointPairs(t *testing.T, record timeline.SketchRecord) []string {
	t.Helper()
	build := newSketchBuild(record)
	for i, c := range record.Curves {
		if err := build.curve(timeline.Step{Name: record.Name}, i, c); err != nil {
			t.Fatal(err)
		}
	}
	build.relations(record)
	var pairs []string
	for _, c := range build.relationCmds {
		if c.ID == "sketch.constraint.midpoint" {
			pairs = append(pairs, fmt.Sprintf("%v@%v", c.Params["point"], c.Params["line"]))
		}
	}
	return pairs
}

func line(token string, x1, y1, x2, y2 float64) timeline.Curve {
	return timeline.Curve{Type: "line", Token: token, Start: &geom.Vec2{x1, y1}, End: &geom.Vec2{x2, y2}}
}

func oneSidedMidpoint(token string) timeline.Constraint {
	return timeline.Constraint{Type: "midpoint", Refs: []string{token}}
}

func TestMidpointWithoutPointTiesBothLinesToOneSharedPoint(t *testing.T) {
	record := timeline.SketchRecord{Name: "Profile",
		Curves:      []timeline.Curve{line("axis", 0, 0, 0, 10), line("edge", -2, 5, 2, 5)},
		Constraints: []timeline.Constraint{oneSidedMidpoint("axis")},
	}

	if got, want := midpointPairs(t, record), []string{"mp1@f0", "mp1@f1"}; !slices.Equal(got, want) {
		t.Fatalf("midpoints = %v, want %v", got, want)
	}
}

func TestMidpointWithoutPointUsesTheSketchPointAlreadyThere(t *testing.T) {
	record := timeline.SketchRecord{Name: "Profile",
		Curves:      []timeline.Curve{line("axis", 0, 0, 0, 10), line("edge", -2, 5, 2, 5)},
		Points:      []timeline.SketchPoint{{Token: "p", At: &geom.Vec2{0, 5}}},
		Constraints: []timeline.Constraint{oneSidedMidpoint("axis")},
	}

	if got, want := midpointPairs(t, record), []string{"fp1@f0"}; !slices.Equal(got, want) {
		t.Fatalf("midpoints = %v, want %v", got, want)
	}
}

func TestMidpointWithoutPointIsLeftOutWhenThePartnerIsNotCertain(t *testing.T) {
	record := timeline.SketchRecord{Name: "Profile",
		Curves:      []timeline.Curve{line("axis", 0, 0, 0, 10), line("edge", -2, 5, 2, 5), line("other", -1, 4, 1, 6)},
		Constraints: []timeline.Constraint{oneSidedMidpoint("axis")},
	}

	if got := midpointPairs(t, record); len(got) != 0 {
		t.Fatalf("midpoints = %v, want none", got)
	}
}

func TestMidpointPartnerTakenFromGeometryIsReported(t *testing.T) {
	record := timeline.SketchRecord{Name: "Profile",
		Curves:      []timeline.Curve{line("axis", 0, 0, 0, 10), line("edge", -2, 5, 2, 5)},
		Constraints: []timeline.Constraint{oneSidedMidpoint("axis")},
	}
	build := newSketchBuild(record)
	for i, c := range record.Curves {
		if err := build.curve(timeline.Step{Name: record.Name}, i, c); err != nil {
			t.Fatal(err)
		}
	}
	build.relations(record)

	if got, want := build.inferredNote(), ", 1 midpoint partners read from geometry"; got != want {
		t.Fatalf("note = %q, want %q", got, want)
	}
}
