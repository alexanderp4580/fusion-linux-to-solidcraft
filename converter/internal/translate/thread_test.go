package translate

import (
	"context"
	"reflect"
	"testing"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
)

type threadWorld struct{ extrudeWorld }

func (threadWorld) Recorded() []timeline.Body {
	return []timeline.Body{{Name: "Body1", Solid: true, Volume: 10, Faces: 5}}
}

func (threadWorld) Faces(context.Context, string) ([]sc.Face, error) {
	faces := []sc.Face{{Index: 0, SurfaceType: "plane"}, {Index: 1, SurfaceType: "cylinder", Point: geom.Vec3{3.1, 1, 0}},
		{Index: 2, SurfaceType: "cylinder", Point: geom.Vec3{4, 9, 0}}}
	for i, radius := range []float64{3.1, 4} {
		faces[i+1].Cylinder = &struct {
			Axis   geom.Vec3 `json:"axis"`
			Origin geom.Vec3 `json:"origin"`
			Radius float64   `json:"radius"`
		}{Axis: geom.Vec3{0, 1, 0}, Radius: radius}
	}
	return faces, nil
}

func threadStep(thread string) timeline.Step {
	return timeline.Step{Name: "Thread2", Entity: "ThreadFeature", Raw: []byte(`{"face_points":[[0,16,-3.6]],"thread":` + thread + `,
		"x":{"props":{"isModeled":true,"threadInfo":{"majorDiameter":0.7908,"minorDiameter":0.70475}}}}`),
		BodiesAfter: []timeline.Body{{Name: "Body1", Solid: true, Volume: 9, Faces: 9}}}
}

func TestAThreadGoesOnTheCylinderOfItsSize(t *testing.T) {
	plan, err := thread{}.Translate(context.Background(), threadWorld{},
		threadStep(`{"full_length":"True","designation":"M8x0.75","class":"6g"}`))
	if err != nil {
		t.Fatal(err)
	}

	got := plan.Candidates[0].Commands[0]
	want := map[string]any{"faces": []map[string]any{{"body": "Body1", "point": geom.Vec3{4, 9, 0}}},
		"designation": "M8x0.75", "class": "6g", "modeled": true, "name": "Thread2"}
	if got.ID != "solid.thread" || !reflect.DeepEqual(got.Params, want) {
		t.Errorf("command = %s %v, want solid.thread %v", got.ID, got.Params, want)
	}
}

func TestAPartThreadKeepsItsLengthAndOffset(t *testing.T) {
	plan, err := thread{}.Translate(context.Background(), threadWorld{},
		threadStep(`{"full_length":"False","designation":"M8x0.75","length":{"expression":"10 mm"},"offset":{"expression":"1 mm"}}`))
	if err != nil {
		t.Fatal(err)
	}

	got := plan.Candidates[0].Commands[0].Params
	if got["length"] != "10 mm" || got["offset"] != "1 mm" {
		t.Errorf("params = %v", got)
	}
}

type twoCylinderWorld struct{ threadWorld }

func (twoCylinderWorld) Faces(context.Context, string) ([]sc.Face, error) {
	faces := []sc.Face{{Index: 0, SurfaceType: "cylinder", Point: geom.Vec3{4, 120, 0}},
		{Index: 1, SurfaceType: "cylinder", Point: geom.Vec3{4, 15, 0}}}
	for i := range faces {
		faces[i].Cylinder = &struct {
			Axis   geom.Vec3 `json:"axis"`
			Origin geom.Vec3 `json:"origin"`
			Radius float64   `json:"radius"`
		}{Axis: geom.Vec3{0, 1, 0}, Radius: 4}
	}
	return faces, nil
}

func TestAThreadPicksTheCylinderAtTheRecordedFacePoints(t *testing.T) {
	plan, err := thread{}.Translate(context.Background(), twoCylinderWorld{},
		threadStep(`{"full_length":"True","designation":"M8x0.75"}`))
	if err != nil {
		t.Fatal(err)
	}

	got := plan.Candidates[0].Commands[0].Params["faces"]
	if want := []map[string]any{{"body": "Body1", "point": geom.Vec3{4, 15, 0}}}; !reflect.DeepEqual(got, want) {
		t.Errorf("faces = %v, want %v", got, want)
	}
}
