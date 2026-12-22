package translate

import (
	"context"
	"reflect"
	"testing"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/timeline"
)

func shellStep(props string) timeline.Step {
	return timeline.Step{Name: "Shell1", Entity: "ShellFeature", Raw: []byte(`{"thickness":{"expression":"5 mm"},"x":{
		"inputs":{"inputEntities":{"items":[{"_":"face","face":{"body":"Body7","point":[185,143,10]}}]}},
		"props":` + props + `}}`)}
}

func TestShellOpensTheRecordedFace(t *testing.T) {
	plan, err := shell{}.Translate(context.Background(), nil, shellStep(`{"insideThickness":{"expression":"5 mm"},"isTangentChain":true}`))
	if err != nil {
		t.Fatal(err)
	}

	got := plan.Candidates[0].Commands[0]
	want := map[string]any{"faces": []geom.Vec3{{185, 143, 10}}, "thickness": "5 mm", "direction": "inside",
		"tangent_chain": true, "body": "Body7", "name": "Shell1"}
	if got.ID != "solid.shell" || !reflect.DeepEqual(got.Params, want) {
		t.Errorf("command = %s %v, want solid.shell %v", got.ID, got.Params, want)
	}
}

func TestShellOutwardsSaysSo(t *testing.T) {
	plan, err := shell{}.Translate(context.Background(), nil, shellStep(`{"outsideThickness":{"expression":"5 mm"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if got := plan.Candidates[0].Commands[0].Params["direction"]; got != "outside" {
		t.Errorf("direction = %v, want outside", got)
	}
}
