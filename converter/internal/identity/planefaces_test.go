package identity

import (
	"testing"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/sc"
)

func topFace(index int, area float64, y float64) sc.Face {
	return sc.Face{Index: index, SurfaceType: "plane", Area: area, Point: geom.Vec3{0, y, 0},
		Centroid: geom.Vec3{0, y, 0}, PlaneNormal: geom.Vec3{0, 1, 0}}
}

func TestAFaceSolidCraftKeepsInPiecesMatchesAsItsCoplanarGroup(t *testing.T) {
	built := []sc.Face{topFace(0, 20, 17), topFace(1, 30, 17), topFace(2, 7, 4)}

	got, err := MatchPlaneFaces(geom.Vec3{0, 17, 0}, geom.Vec3{0, 1, 0}, 50, built)

	if err != nil || len(got) != 2 || got[0].Index != 0 || got[1].Index != 1 {
		t.Fatalf("faces = %v, err = %v, want faces 0 and 1", got, err)
	}
	if _, err := MatchPlaneFaces(geom.Vec3{0, 17, 0}, geom.Vec3{0, 1, 0}, 45, built); err == nil {
		t.Error("pieces that do not add up to the recorded area must not match")
	}
}
