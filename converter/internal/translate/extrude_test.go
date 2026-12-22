package translate

import (
	"context"
	"slices"
	"testing"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
)

type extrudeWorld struct{ World }

func (extrudeWorld) Profiles(context.Context, string) ([]sc.Profile, error) {
	return []sc.Profile{
		{Index: 13, Area: 2, Centroid: geom.Vec2{-1, 0}},
		{Index: 14, Area: 2, Centroid: geom.Vec2{1, 0}},
	}, nil
}
func (extrudeWorld) Recorded() []timeline.Body { return []timeline.Body{{Name: "Body1", Solid: true}} }

func TestExtrudeRegionsDoNotDependOnTheRecordedProfileOrder(t *testing.T) {
	left := `{"sketch":"Sketch3","centroid_model":[-1,0,0],"area_mm2":2}`
	right := `{"sketch":"Sketch3","centroid_model":[1,0,0],"area_mm2":2}`
	for _, order := range []string{left + "," + right, right + "," + left} {
		step := timeline.Step{Name: "Extrude4", Entity: "ExtrudeFeature", Raw: []byte(`{"operation":"0","extent_type":"0",
			"extent_definition":"DistanceExtentDefinition","start_definition":"ProfilePlaneStartDefinition",
			"distance":{"expression":"4 mm"},"profile_count":2,"profiles":[` + order + `]}`)}

		plan, err := extrude{}.Translate(context.Background(), extrudeWorld{}, step)
		if err != nil {
			t.Fatal(err)
		}
		if picks, _ := plan.Candidates[0].Commands[0].Params["profiles"].([]int); !slices.Equal(picks, []int{14, 13}) {
			t.Errorf("recorded order %s: regions = %v, want [14 13]", order, picks)
		}
	}
}

func TestASymmetricExtrudeKeepsTheDistanceReading(t *testing.T) {
	for full, convention := range map[string]string{"false": "legacy_per_side", "true": "total_distance"} {
		step := timeline.Step{Name: "Extrude1", Entity: "ExtrudeFeature", Raw: []byte(`{"operation":"3","extent_type":"2",
			"extent_definition":"SymmetricExtentDefinition","start_definition":"ProfilePlaneStartDefinition",
			"distance":{"expression":"25 mm"},"profile_count":1,"profiles":[{"sketch":"Sketch3","centroid_model":[-1,0,0],"area_mm2":2}],
			"x":{"props":{"extentOne":{"isFullLength":` + full + `}}}}`),
			BodiesAfter: []timeline.Body{{Name: "Body1", Solid: true}, {Name: "Body2", Solid: true}}}

		plan, err := extrude{}.Translate(context.Background(), extrudeWorld{}, step)
		if err != nil {
			t.Fatal(err)
		}

		got := plan.Candidates[0].Commands[0].Params
		if got["direction"] != "symmetric" || got["convention"] != convention || got["distance"] != "25 mm" {
			t.Errorf("full length %s: params = %v", full, got)
		}
	}
}

func TestASymmetricExtrudeOfAFaceIsSymmetricToo(t *testing.T) {
	step := timeline.Step{Name: "Extrude1", Entity: "ExtrudeFeature", Raw: []byte(`{"operation":"0","extent_type":"2",
		"extent_definition":"SymmetricExtentDefinition","start_definition":"ProfilePlaneStartDefinition",
		"distance":{"expression":"25 mm"},"profile_count":1,"profile_faces":[{"body":"Body1","point":[0,0,0],"normal":[0,0,1],"area_mm2":4}]}`)}

	plan, err := extrude{}.Translate(context.Background(), symmetricFaceWorld{}, step)
	if err != nil {
		t.Fatal(err)
	}

	if got := plan.Candidates[0].Commands[0].Params; got["direction"] != "symmetric" {
		t.Errorf("params = %v", got)
	}
}

type symmetricFaceWorld struct{ extrudeWorld }

func (symmetricFaceWorld) Faces(context.Context, string) ([]sc.Face, error) {
	return []sc.Face{{Index: 0, Name: "F1", Area: 4, SurfaceType: "plane", PlaneNormal: geom.Vec3{0, 0, 1}}}, nil
}

type separateBodiesWorld struct{ extrudeWorld }

func (separateBodiesWorld) Recorded() []timeline.Body {
	return []timeline.Body{{Name: "Body1", Solid: true, Volume: 1}, {Name: "Body2", Solid: true, Volume: 1},
		{Name: "Body3", Solid: true, Volume: 1}}
}

func TestAJoinTargetsTheSurvivorAndTheBodiesItAbsorbs(t *testing.T) {
	step := timeline.Step{Name: "Extrude3", Entity: "ExtrudeFeature", Raw: []byte(`{"operation":"0","extent_type":"0",
		"extent_definition":"DistanceExtentDefinition","start_definition":"ProfilePlaneStartDefinition",
		"distance":{"expression":"1 mm"},"profile_count":1,"profiles":[{"sketch":"Sketch3","centroid_model":[-1,0,0],"area_mm2":2}]}`),
		BodiesAfter: []timeline.Body{{Name: "Body2", Solid: true, Volume: 4}, {Name: "Body3", Solid: true, Volume: 1}}}

	plan, err := extrude{}.Translate(context.Background(), separateBodiesWorld{}, step)
	if err != nil {
		t.Fatal(err)
	}

	if got, _ := plan.Candidates[0].Commands[0].Params["targets"].([]string); !slices.Equal(got, []string{"Body2", "Body1"}) {
		t.Errorf("targets = %v, want [Body2 Body1]", got)
	}
	if got := plan.Candidates[0].Commands[0].Params["touching"]; got != "one_body" {
		t.Errorf("touching = %v, want one_body: Fusion keeps edge contact as one body", got)
	}
}

func twoSketchStep(operation string) timeline.Step {
	return timeline.Step{Name: "Extrude1", Entity: "ExtrudeFeature", Raw: []byte(`{"operation":"` + operation + `","extent_type":"0",
		"extent_definition":"DistanceExtentDefinition","start_definition":"ProfilePlaneStartDefinition",
		"distance":{"expression":"2 mm"},"profile_count":2,"profiles":[{"sketch":"PCB","centroid_model":[-1,0,0],"area_mm2":2},
		{"sketch":"Bottom","centroid_model":[1,0,0],"area_mm2":2}]}`),
		BodiesAfter: []timeline.Body{{Name: "Body1", Solid: true}, {Name: "Body2", Solid: true}}}
}

func TestExtrudingProfilesOfTwoSketchesJoinsTheSecondOntoTheFirst(t *testing.T) {
	plan, err := extrude{}.Translate(context.Background(), extrudeWorld{}, twoSketchStep("3"))
	if err != nil {
		t.Fatal(err)
	}

	commands := plan.Candidates[0].Commands
	if len(commands) != 2 {
		t.Fatalf("commands = %v, want one per sketch", commands)
	}
	first, second := commands[0].Params, commands[1].Params
	if first["sketch"] != "PCB" || first["operation"] != "new" || first["body_name"] != "Body2" || first["name"] != "Extrude1" {
		t.Errorf("first = %v", first)
	}
	targets, _ := second["targets"].([]string)
	if second["sketch"] != "Bottom" || second["operation"] != "join" || !slices.Equal(targets, []string{"Body2"}) || second["name"] != "Extrude1 (2)" {
		t.Errorf("second = %v", second)
	}
}

func TestIntersectingProfilesOfTwoSketchesIsUnsupported(t *testing.T) {
	if _, err := (extrude{}).Translate(context.Background(), extrudeWorld{}, twoSketchStep("2")); err == nil {
		t.Fatal("two intersects in a row are not one intersect with both profiles")
	}
}

type twoFaceWorld struct{ extrudeWorld }

func (twoFaceWorld) Faces(_ context.Context, body string) ([]sc.Face, error) {
	z := map[string]float64{"Body1": 1, "Body2": 7}[body]
	return []sc.Face{{Index: 0, Name: body, Area: 4, SurfaceType: "plane", PlaneNormal: geom.Vec3{0, -1, 0}, Point: geom.Vec3{0, 0, z}}}, nil
}

func TestAFaceExtrudeAlsoTriesTheSecondFaceNamedByTheFeature(t *testing.T) {
	step := timeline.Step{Name: "Extrude7", Entity: "ExtrudeFeature", Raw: []byte(`{"operation":"0","extent_type":"0",
		"extent_definition":"DistanceExtentDefinition","start_definition":"ProfilePlaneStartDefinition","distance":{"expression":"5 mm"},
		"profile_count":1,"profile_faces":[{"body":"Body1","point":[0,0,1],"normal":[0,-1,0],"area_mm2":4}],
		"x":{"props":{"profile":{"_":"face","face":{"body":"Body2","point":[0,0,7],"area_mm2":4,"surface":{"type":"Plane","normal":[0,-1,0]}}}}}}`),
		BodiesAfter: []timeline.Body{{Name: "Body1", Solid: true, Volume: 4}}}

	plan, err := extrude{}.Translate(context.Background(), twoFaceWorld{}, step)
	if err != nil {
		t.Fatal(err)
	}

	if len(plan.Candidates) != 2 || len(plan.Candidates[0].Commands) != 1 || len(plan.Candidates[1].Commands) != 2 {
		t.Fatalf("candidates = %v", plan.Candidates)
	}
	second := plan.Candidates[1].Commands[1].Params
	targets, _ := second["targets"].([]string)
	if second["face_body"] != "Body2" || second["name"] != "Extrude7 (2)" || !slices.Equal(targets, []string{"Body1"}) {
		t.Errorf("second = %v", second)
	}
}
