package translate

import (
	"context"
	"reflect"
	"testing"

	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
)

type combineWorld struct {
	splitWorld
	recorded []timeline.Body
}

func (w combineWorld) Recorded() []timeline.Body { return w.recorded }

func TestAJoinIntoANewComponentKeepsTheTargetAndNamesTheResult(t *testing.T) {
	step := timeline.Step{Name: "Combine1", Entity: "CombineFeature", Raw: []byte(`{"operation":"0","keep_tools":false,
		"x":{"inputs":{"targetBody":{"body":{"name":"Body8"}},"toolBodies":{"items":[{"body":{"name":"Body7"}}]}}}}`),
		BodiesAfter: []timeline.Body{{Name: "Body8", Volume: 4}, {Name: "Body1 #2", Volume: 58}}}
	world := combineWorld{recorded: []timeline.Body{{Name: "Body8", Volume: 4}, {Name: "Body7", Volume: 54}}}

	plan, err := combine{}.Translate(context.Background(), world, step)
	if err != nil {
		t.Fatal(err)
	}

	want := []sc.Command{
		cmd("solid.combine", map[string]any{"target": "Body7", "tools": []string{"Body8"}, "operation": "join", "keep_tools": true, "name": "Combine1"}),
		cmd("body.rename", map[string]any{"body": "Body7", "name": "Body1 #2"}),
	}
	if got := plan.Candidates[0].Commands; !reflect.DeepEqual(got, want) {
		t.Errorf("commands = %v, want %v", got, want)
	}
}
