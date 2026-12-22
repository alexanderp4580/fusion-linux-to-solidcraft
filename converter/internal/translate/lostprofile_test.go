package translate

import (
	"context"
	"testing"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/timeline"
)

type emptyWorld struct{ World }

func (emptyWorld) Recorded() []timeline.Body { return nil }

func lostProfileStep(volume float64) timeline.Step {
	return timeline.Step{Name: "Extrude1", Entity: "ExtrudeFeature", Raw: []byte(`{"operation":"3","extent_type":"0",
		"extent_definition":"DistanceExtentDefinition","start_definition":"ProfilePlaneStartDefinition","distance":{"expression":"2.5 mm","value_mm":2.5}}`),
		BodiesAfter: []timeline.Body{{Name: "Body1", Solid: true, Faces: 6, Volume: volume,
			BBox: geom.BBox{{1, -1, 32}, {11, 19, 34.5}}}}}
}

func TestBoxWhoseSketchWasDeletedIsDrawnAndExtruded(t *testing.T) {
	plan, err := extrude{}.Translate(context.Background(), emptyWorld{}, lostProfileStep(500))
	if err != nil {
		t.Fatal(err)
	}

	commands := plan.Candidates[0].Commands
	last := commands[len(commands)-1]
	if len(commands) != 7 || last.ID != "solid.extrude" || last.Params["distance"] != "2.5 mm" || last.Params["body_name"] != "Body1" {
		t.Fatalf("commands = %v", commands)
	}
}

func TestBodyThatIsNotABoxIsNotInvented(t *testing.T) {
	if _, err := (extrude{}).Translate(context.Background(), emptyWorld{}, lostProfileStep(400)); err == nil {
		t.Fatal("want the missing profile error")
	}
}
