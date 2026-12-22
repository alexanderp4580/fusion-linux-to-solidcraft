package main

import (
	"testing"

	"fusionexport/converter/internal/sc"
)

func TestASplitsSketchIDIsTheOneAReplayOfTheScriptGives(t *testing.T) {
	script := []sc.Command{
		{ID: "sketch.create", Params: map[string]any{"name": "Sketch1"}},
		{ID: "solid.split_body", Params: map[string]any{"sketch": 34}, SketchName: "Sketch1"},
		{ID: "solid.split_body", Params: map[string]any{"sketch": 40}, SketchName: "Sketch1"},
	}
	var prefixes []int
	replay := func(prefix []sc.Command) (map[string]int, error) {
		prefixes = append(prefixes, len(prefix))
		return map[string]int{"Sketch1": 11}, nil
	}

	if err := resolveSketchIDs(script, replay); err != nil {
		t.Fatal(err)
	}

	if script[1].Params["sketch"] != 11 || script[2].Params["sketch"] != 11 {
		t.Errorf("sketch ids = %v, %v, want 11", script[1].Params["sketch"], script[2].Params["sketch"])
	}
	if len(prefixes) != 1 || prefixes[0] != 1 {
		t.Errorf("replayed prefixes = %v, want one replay of the 1 command before the first split", prefixes)
	}
}
