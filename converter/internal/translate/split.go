package translate

import (
	"context"
	"fmt"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
)

type split struct{}

func (split) Entity() string { return "SplitBodyFeature" }

func (split) Translate(ctx context.Context, w World, s timeline.Step) (Plan, error) {
	sp, err := s.Split()
	if err != nil {
		return Plan{}, err
	}
	if len(sp.Bodies()) != 1 {
		return Plan{}, unsupported(s, fmt.Sprintf("%d split bodies", len(sp.Bodies())))
	}
	tool, described, err := splitTool(ctx, w, s, sp)
	if err != nil {
		return Plan{}, err
	}
	created, changed := timeline.Delta(w.Recorded(), s.BodiesAfter)
	base := cloneParams(tool)
	base["body"], base["body_names"], base["name"] = sp.Bodies()[0], created, s.Name
	label := fmt.Sprintf("split %s by %s (%d new, %d changed)", sp.Bodies()[0], described, len(created), len(changed))
	command := func(params map[string]any) sc.Command {
		c := cmd("solid.split_body", params)
		if sp.ToolKind() == "sketch_entity" {
			c.SketchName = sp.ToolSketch()
		}
		if sp.ToolKind() == "face" {
			c.Retry = []map[string]any{{"tool_plane": true}}
		}
		return c
	}
	plan := Plan{}
	if kept := keptPiece(s, sp.Bodies()[0]); kept != nil {
		pinned := cloneParams(base)
		pinned["keep_name_at"] = kept
		plan.Candidates = append(plan.Candidates, Candidate{Label: label + ", name kept at a face of the retained piece", Commands: []sc.Command{command(pinned)}})
	}
	plan.Candidates = append(plan.Candidates, Candidate{Label: label + ", usual piece order", Commands: []sc.Command{command(base)}})
	if len(created) == 1 && len(changed) == 1 {
		swapped := []sc.Command{command(base),
			cmd("body.rename", map[string]any{"body": changed[0], "name": "fusion2sc-swap"}),
			cmd("body.rename", map[string]any{"body": created[0], "name": changed[0]}),
			cmd("body.rename", map[string]any{"body": "fusion2sc-swap", "name": created[0]})}
		plan.Candidates = append(plan.Candidates, Candidate{Label: label + ", piece names swapped", Commands: swapped})
	}
	return plan, nil
}

func splitTool(ctx context.Context, w World, s timeline.Step, sp timeline.Split) (map[string]any, string, error) {
	switch sp.ToolKind() {
	case "construction_plane":
		origin, normal := sp.ToolPlane()
		if normal == (geom.Vec3{}) {
			return nil, "", s.Missing("x.inputs.splittingTool.normal", "no plane recorded")
		}
		return map[string]any{"plane": map[string]any{"origin": origin, "normal": normal}}, fmt.Sprintf("plane %v %v", origin, normal), nil
	case "face":
		face := sp.ToolFace()
		if face.Body == "" {
			return nil, "", s.Missing("x.inputs.splittingTool.face", "no face recorded")
		}
		return map[string]any{"tool": map[string]any{"body": face.Body, "point": face.Point}}, "a face of " + face.Body, nil
	case "sketch_entity":
		return sketchTool(ctx, w, s, sp)
	}
	return nil, "", unsupported(s, "splitting tool "+sp.ToolKind())
}

func sketchTool(ctx context.Context, w World, s timeline.Step, sp timeline.Split) (map[string]any, string, error) {
	line, err := recordedCurve(w, s, sp.ToolSketch(), sp.ToolToken(), "x.inputs.splittingTool.token")
	if err != nil {
		return nil, "", err
	}
	sketchID, err := w.SketchID(ctx, sp.ToolSketch())
	if err != nil {
		return nil, "", err
	}
	return map[string]any{"sketch": sketchID, "line": line, "extend": sp.Extended()},
		fmt.Sprintf("curve %s of %s", line, sp.ToolSketch()), nil
}

func cloneParams(p map[string]any) map[string]any {
	out := make(map[string]any, len(p)+1)
	for k, v := range p {
		out[k] = v
	}
	return out
}

// keptPiece is a point on the largest recorded face of the piece that keeps the original body's name.
func keptPiece(s timeline.Step, name string) []float64 {
	var best *timeline.FaceRecord
	for i := range s.Faces {
		if s.Faces[i].Body == name && (best == nil || s.Faces[i].Area > best.Area) {
			best = &s.Faces[i]
		}
	}
	if best == nil {
		return nil
	}
	return best.Point[:]
}
