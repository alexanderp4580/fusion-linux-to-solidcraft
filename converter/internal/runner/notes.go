package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"

	"fusionexport/converter/internal/gate"
	"fusionexport/converter/internal/report"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
	"fusionexport/converter/internal/translate"
)

// difference is a step outside the strict limits and inside the functional ones: the strict diffs that were exceeded.
type difference struct {
	diffs []gate.Diff
}

// tolerance is the strict limit plus what earlier steps already differ by, so a step is judged on what it adds.
func (r *Runner) tolerance(st *state) gate.Tolerances {
	return gate.Inherit(r.opts.Tolerance, st.inherited)
}

func functionalReason() string {
	t, face := gate.Functional()
	return fmt.Sprintf("outside the strict tolerance, inside the functional one (volume %g + %g relative, area %g + %g relative, centre %g mm, box %g mm, recorded face area %g + %g relative)",
		t.VolumeAbs, t.VolumeRel, t.AreaAbs, t.AreaRel, t.Center, t.Box, face.Abs, face.Rel)
}

var unsafeName = regexp.MustCompile(`[^A-Za-z0-9_]`)

// annotate renames the step's feature and stores the details in a text parameter: a SolidCraft timeline step has no note field.
func (r *Runner) annotate(ctx context.Context, s timeline.Step, note report.Note) []sc.Command {
	tag := "differs from Fusion"
	if note.Kind == string(report.Frozen) {
		tag = "frozen from Fusion"
	}
	text := strings.Join(append([]string{note.Reason}, note.Details...), "; ")
	cmds := []sc.Command{
		{ID: "timeline.rename", Params: map[string]any{"feature": s.Name, "name": fmt.Sprintf("%s [%s]", s.Name, tag)}},
		{ID: "parameters.add", Params: map[string]any{"name": "fusion_note_" + unsafeName.ReplaceAllString(s.Name, "_"),
			"expression": tag, "unit": "text", "comment": text}},
	}
	var applied []sc.Command
	for _, c := range cmds {
		if _, err := r.eng.Apply(ctx, c); err != nil {
			r.log.Warn("note.failed", "step", s.Index, "command", c.ID, "error", err)
			continue
		}
		applied = append(applied, c)
	}
	return applied
}

// freeSketchNames renames a SolidCraft feature that already carries the name of a sketch about to be created.
// SolidCraft names the sketches of its own hole and extrude features Sketch<n>, and Fusion's later sketches may use the same names.
func (r *Runner) freeSketchNames(ctx context.Context, cands []translate.Candidate) ([]translate.Candidate, error) {
	var taken map[string]bool
	for i, cand := range cands {
		var renames []sc.Command
		commands := cand.Commands
		if cand.Sketch != nil {
			commands = []sc.Command{cand.Sketch.Create}
		}
		for _, c := range commands {
			name, _ := c.Params["name"].(string)
			if c.ID != "sketch.create" || name == "" {
				continue
			}
			if taken == nil {
				var err error
				if taken, err = r.featureNames(ctx); err != nil {
					return nil, err
				}
			}
			if taken[name] {
				renames = append(renames, sc.Command{ID: "timeline.rename", Params: map[string]any{"feature": name, "name": name + " (SolidCraft)"}})
			}
		}
		if cand.Sketch != nil {
			cand.Sketch.Before = renames
			continue
		}
		cands[i].Commands = append(renames, cand.Commands...)
	}
	return cands, nil
}

func (r *Runner) featureNames(ctx context.Context) (map[string]bool, error) {
	reply, err := r.eng.Apply(ctx, sc.Command{ID: "document.inspect", Params: map[string]any{"timeline": true}})
	if err != nil {
		return nil, fmt.Errorf("list timeline features: %w", err)
	}
	var doc struct {
		Timeline []struct {
			Name string `json:"name"`
		} `json:"timeline"`
	}
	if err := json.Unmarshal(reply.Raw, &doc); err != nil {
		return nil, fmt.Errorf("decode timeline features: %w", err)
	}
	names := make(map[string]bool, len(doc.Timeline))
	for _, f := range doc.Timeline {
		names[f.Name] = true
	}
	return names, nil
}
