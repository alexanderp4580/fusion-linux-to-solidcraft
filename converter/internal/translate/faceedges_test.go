package translate

import (
	"context"
	"reflect"
	"testing"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
)

type faceWorld struct {
	edgeWorld
	faces []sc.Face
}

func (w faceWorld) Faces(context.Context, string) ([]sc.Face, error) { return w.faces, nil }

func faceChamfer(t *testing.T, faces ...sc.Face) (Plan, error) {
	t.Helper()
	step := timeline.Step{Name: "Chamfer1", Entity: "ChamferFeature", Raw: []byte(`{"edge_sets":[{"kind":"EqualDistanceChamferEdgeSet",
		"distance":{"expression":"1 mm"},"edge_points":[[3,0,5],[5,0,0]],
		"edge_refs":[{"curve":"Plane","body":"Body1"},{"point":[5,0,0],"length_mm":10,"curve":"Line3D","body":"Body1"}]}]}`)}
	return chamfer{}.Translate(context.Background(), faceWorld{faces: faces}, step)
}

func plane(z float64) sc.Face {
	return sc.Face{SurfaceType: "plane", Point: geom.Vec3{1, 1, z}, PlaneNormal: geom.Vec3{0, 0, 1}}
}

func TestASelectedFaceBlendsEveryEdgeInItsPlane(t *testing.T) {
	plan, err := faceChamfer(t, plane(5), plane(9))
	if err != nil {
		t.Fatal(err)
	}

	want := []map[string]any{{"body": "Body1", "index": 1}, {"body": "Body1", "index": 0}}
	if got := plan.Candidates[0].Commands[0].Params["edges"]; !reflect.DeepEqual(got, want) {
		t.Errorf("edges = %v, want %v", got, want)
	}
}

func TestASelectedFaceWithTwoPossiblePlanesIsRefused(t *testing.T) {
	side := sc.Face{SurfaceType: "plane", Point: geom.Vec3{3, 9, 9}, PlaneNormal: geom.Vec3{1, 0, 0}}

	if _, err := faceChamfer(t, plane(5), side); err == nil {
		t.Fatal("the face of the point is not known, so its edges must not be guessed")
	}
}
