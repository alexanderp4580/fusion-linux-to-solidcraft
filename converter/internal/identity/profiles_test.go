package identity

import (
	"testing"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
)

func matchOne(built ...sc.Profile) ([]int, error) {
	rec := timeline.ProfileRecord{Sketch: "Sketch2", Area: 70.720339, Centroid: geom.Vec3{11.539, -37.079, 0}}
	return MatchProfiles([]timeline.ProfileRecord{rec}, built)
}

func TestProfileAreaMeasuredAtLowAccuracyStillFindsItsRegion(t *testing.T) {
	picks, err := matchOne(sc.Profile{Index: 4, Area: 70.712649, Centroid: geom.Vec2{11.5408, -37.0785}})
	if err != nil || picks[0] != 4 {
		t.Fatalf("picks = %v, %v, want region 4", picks, err)
	}
}

func TestExactRegionWinsOverANearlyEqualNeighbour(t *testing.T) {
	picks, err := matchOne(
		sc.Profile{Index: 1, Area: 70.712649, Centroid: geom.Vec2{11.539, -37.079}},
		sc.Profile{Index: 2, Area: 70.720339, Centroid: geom.Vec2{11.539, -37.079}})
	if err != nil || picks[0] != 2 {
		t.Fatalf("picks = %v, %v, want region 2", picks, err)
	}
}

func TestProfileRegionFurtherThanTheAccuracyMarginIsNoMatch(t *testing.T) {
	if _, err := matchOne(sc.Profile{Index: 4, Area: 70.6, Centroid: geom.Vec2{11.539, -37.079}}); err == nil {
		t.Fatal("a region 0.2% smaller must not be picked")
	}
}
