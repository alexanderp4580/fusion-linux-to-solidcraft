package translate

import (
	"strings"
	"testing"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/timeline"
)

func projectedRecord() timeline.SketchRecord {
	return timeline.SketchRecord{Name: "Sketch1",
		Curves:  []timeline.Curve{{Type: "line", Token: "edge", Reference: true, Start: &geom.Vec2{0, 0}, End: &geom.Vec2{10, 0}}},
		Sources: map[string]timeline.Source{"edge": {Kind: "BRepEdge", Body: "Body1", Point: &geom.Vec3{5, 0, 0}}},
	}
}

func TestPlainCopyOfAProjectedCurveIsReportedAsAMissingLink(t *testing.T) {
	gaps := unlinked(projectedRecord())

	if len(gaps) != 1 || !strings.Contains(gaps[0], "1 projected") {
		t.Fatalf("gaps = %v", gaps)
	}
}

func TestSketchWithoutProjectionsHasNoMissingLink(t *testing.T) {
	record := projectedRecord()
	record.Curves[0].Reference = false

	if gaps := unlinked(record); len(gaps) != 0 {
		t.Fatalf("gaps = %v", gaps)
	}
}
