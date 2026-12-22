package timeline

import (
	"reflect"
	"testing"

	"fusionexport/converter/internal/geom"
)

func TestAHoleAtASinglePointUsesTheRecordedPosition(t *testing.T) {
	step := Step{Name: "Hole1", Raw: []byte(`{"x":{"props":{"position":{"_":"point","mm":[2.75,2.75,5]}},
		"inputs":{"holePositionDefinition":{"type":"AtCenterHolePositionDefinition"}}}}`)}

	h, err := step.Hole()
	if err != nil {
		t.Fatal(err)
	}

	if want := []geom.Vec3{{2.75, 2.75, 5}}; !reflect.DeepEqual(h.Positions(), want) {
		t.Errorf("positions = %v, want %v", h.Positions(), want)
	}
}
