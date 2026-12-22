package runner

import (
	"context"
	"encoding/json"
	"testing"

	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/translate"
)

type namedEngine struct{ Engine }

func (namedEngine) Apply(context.Context, sc.Command) (sc.Reply, error) {
	return sc.Reply{Raw: json.RawMessage(`{"timeline":[{"name":"Sketch2"}]}`)}, nil
}

func TestPhasedSketchAlsoFreesATakenName(t *testing.T) {
	plan := &translate.SketchPlan{Create: sc.Command{ID: "sketch.create", Params: map[string]any{"name": "Sketch2"}}}

	got, err := New(namedEngine{}, nil, nil, Options{}).freeSketchNames(context.Background(), []translate.Candidate{{Sketch: plan}})
	if err != nil {
		t.Fatal(err)
	}

	if before := got[0].Sketch.Before; len(before) != 1 || before[0].ID != "timeline.rename" {
		t.Fatalf("before = %v, want one rename", before)
	}
}
