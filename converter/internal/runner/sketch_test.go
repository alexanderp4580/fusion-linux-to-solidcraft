package runner

import (
	"testing"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/timeline"
)

func TestLineDrawnFromItsOtherEndIsTheSameLine(t *testing.T) {
	recorded := timeline.Curve{Type: "line", Start: &geom.Vec2{-25, 95}, End: &geom.Vec2{-25, 5}}
	built := solvedCurve{Type: "line", StartAt: &geom.Vec2{-25, 5}, EndAt: &geom.Vec2{-25, 95}}

	if diffs := compareCurve("Sketch2", "l4", recorded, built); len(diffs) != 0 {
		t.Fatalf("diffs = %v, want none", diffs)
	}
}

func TestLineWithAMovedEndStillDiffers(t *testing.T) {
	recorded := timeline.Curve{Type: "line", Start: &geom.Vec2{-25, 95}, End: &geom.Vec2{-25, 5}}
	built := solvedCurve{Type: "line", StartAt: &geom.Vec2{-25, 6}, EndAt: &geom.Vec2{-25, 95}}

	if diffs := compareCurve("Sketch2", "l4", recorded, built); len(diffs) == 0 {
		t.Fatal("want a difference for a moved end")
	}
}
