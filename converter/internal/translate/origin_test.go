package translate

import (
	"testing"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/timeline"
)

func originRecord() timeline.SketchRecord {
	return timeline.SketchRecord{Name: "Outline",
		Curves:      []timeline.Curve{{Type: "line", Token: "line", PointTokens: map[string]string{"start": "a", "end": "b"}, Start: &geom.Vec2{0, 0}, End: &geom.Vec2{10, 0}}},
		Points:      []timeline.SketchPoint{{Token: "o", Fixed: true, At: &geom.Vec2{0, 0}}},
		Constraints: []timeline.Constraint{{Type: "coincident", Refs: []string{"o", "a"}}},
	}
}

func built(t *testing.T, record timeline.SketchRecord) *sketchBuild {
	t.Helper()
	b := newSketchBuild(record)
	for i, c := range record.Curves {
		if err := b.curve(timeline.Step{Name: record.Name}, i, c); err != nil {
			t.Fatal(err)
		}
	}
	b.relations(record)
	return b
}

func TestPointOnTheOriginIsTiedToTheOriginNotLocked(t *testing.T) {
	b := built(t, originRecord())

	if len(b.relationCmds) != 1 || b.relationCmds[0].ID != "sketch.constraint.coincident" || b.relationCmds[0].Params["a"] != "origin" || b.relationCmds[0].Params["b"] != "f0.start" {
		t.Fatalf("commands = %v", b.relationCmds)
	}
}

func TestCoincidenceSwallowedByASharedPointIsAGap(t *testing.T) {
	record := originRecord()
	record.Points = nil
	record.Constraints[0].Refs = []string{"a", "a"}

	if gaps := built(t, record).gaps(record); len(gaps) != 1 {
		t.Fatalf("gaps = %v", gaps)
	}
}
