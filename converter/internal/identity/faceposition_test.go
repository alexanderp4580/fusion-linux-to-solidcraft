package identity

import (
	"testing"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
)

func TestFaceAShadeOffItsRecordedAxisMatchesOnlyAtTheWiderPosition(t *testing.T) {
	recorded := []timeline.FaceRecord{{Body: "Body1", Area: 3, BBox: geom.BBox{{0, 0, 0}, {2, 2, 2}},
		Surface: timeline.SurfaceRecord{Type: "Cylinder", Origin: geom.Vec3{1, 1, 0}, Axis: geom.Vec3{0, 0, 1}, Radius: 1}}}
	built := []sc.Face{{SurfaceType: "cylinder", Area: 3, Centroid: geom.Vec3{1, 1, 1}}}
	built[0].Cylinder = &struct {
		Axis   geom.Vec3 `json:"axis"`
		Origin geom.Vec3 `json:"origin"`
		Radius float64   `json:"radius"`
	}{Axis: geom.Vec3{0, 0, 1}, Origin: geom.Vec3{1, 1.0000012, 0}, Radius: 1}
	area := geom.AreaLimit{Abs: 1e-5}

	if _, err := MatchFacesWithin(recorded, built, area, 1e-6); err == nil {
		t.Error("a 1.2e-6 mm offset must not match at 1e-6 mm")
	}
	if _, err := MatchFacesWithin(recorded, built, area, 1e-5); err != nil {
		t.Errorf("a 1.2e-6 mm offset must match at 1e-5 mm: %v", err)
	}
}
