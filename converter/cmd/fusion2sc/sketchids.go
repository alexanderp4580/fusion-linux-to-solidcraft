package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"fusionexport/converter/internal/sc"
)

// resolveSketchIDs replaces the live session's sketch ids: SolidCraft does not reuse the ids that a rejected candidate took, so a replay numbers features differently.
func resolveSketchIDs(script []sc.Command, replay func([]sc.Command) (map[string]int, error)) error {
	known := map[string]int{}
	for i, c := range script {
		if c.SketchName == "" {
			continue
		}
		if _, ok := known[c.SketchName]; !ok {
			ids, err := replay(script[:i])
			if err != nil {
				return err
			}
			for name, id := range ids {
				known[name] = id
			}
		}
		id, ok := known[c.SketchName]
		if !ok {
			return fmt.Errorf("sketch %q is not in the replayed design", c.SketchName)
		}
		c.Params["sketch"] = id
	}
	return nil
}

func replaySketchIDs(ctx context.Context, cli string) func([]sc.Command) (map[string]int, error) {
	return func(prefix []sc.Command) (map[string]int, error) {
		dir, err := os.MkdirTemp("", "fusion2sc-ids-")
		if err != nil {
			return nil, err
		}
		defer os.RemoveAll(dir)
		script, results := filepath.Join(dir, "script.json"), filepath.Join(dir, "results.json")
		commands := append(slices.Clone(prefix), sc.Command{ID: "document.inspect", Params: map[string]any{}})
		raw, err := json.Marshal(map[string]any{"commands": commands})
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(script, raw, 0o600); err != nil {
			return nil, err
		}
		if out, err := exec.CommandContext(ctx, cli, "run", script, "--results", "--json-out", results, "--quiet").CombinedOutput(); err != nil {
			return nil, fmt.Errorf("replay for sketch ids: %w: %s", err, strings.TrimSpace(string(out)))
		}
		return sketchIDsOf(results)
	}
}

func sketchIDsOf(path string) (map[string]int, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var results []struct {
		Sketches []struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
		} `json:"sketches"`
	}
	if err := json.Unmarshal(raw, &results); err != nil || len(results) == 0 {
		return nil, fmt.Errorf("decode replay results: %v", err)
	}
	ids := map[string]int{}
	for _, sketch := range results[len(results)-1].Sketches {
		ids[sketch.Name] = sketch.ID
	}
	return ids, nil
}
