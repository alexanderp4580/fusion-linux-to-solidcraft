package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
)

// blendOwner reads the feature id that SolidCraft puts at the start of a blend face name: F<id>:blend(...).
func blendOwner(name string) (int, bool) {
	head, rest, ok := strings.Cut(name, ":blend(")
	if !ok || !strings.HasPrefix(head, "F") {
		return 0, false
	}
	id, err := strconv.Atoi(head[1:])
	_ = rest
	return id, err == nil
}

// touchesBlend reports whether a blend face name has the moved face as one of its two parents.
func touchesBlend(blend, moved string) bool {
	return strings.Contains(blend, "("+moved+"|") || strings.Contains(blend, "|"+moved+")")
}

type blendFeature struct {
	id    int
	name  string
	typ   string
	def   map[string]any
	edges []string
}

// lift builds a face edit (offset or draft) around the blends that sit on the edited faces: it suppresses the chamfer and fillet
// features that made those blends, applies the edit, and applies the same features again on the edges that kept their names.
func (r *Runner) lift(ctx context.Context, s timeline.Step, offset sc.Command, touched map[string]bool) ([]sc.Command, error) {
	body, _ := offset.Params["body"].(string)
	blends, err := r.blendFeatures(ctx, body, offset)
	if err != nil {
		return nil, err
	}
	var kept []sc.Command
	apply := func(c sc.Command) error {
		reply, err := r.eng.Apply(ctx, c)
		if err != nil {
			return err
		}
		for _, n := range reply.Touched() {
			touched[n] = true
		}
		kept = append(kept, c)
		return nil
	}
	names := make([]string, len(blends))
	for i, b := range blends {
		names[i] = b.name
	}
	if err := apply(sc.Command{ID: "timeline.suppress", Params: map[string]any{"features": names, "suppressed": true}}); err != nil {
		return nil, err
	}
	for _, b := range blends {
		retired := sc.Command{ID: "timeline.rename", Params: map[string]any{"feature": b.name, "name": b.name + " (suppressed: re-applied after " + s.Name + ")"}}
		if err := apply(retired); err != nil {
			return nil, err
		}
	}
	if err := apply(offset); err != nil {
		return nil, err
	}
	for _, b := range blends {
		again, err := r.reapply(ctx, body, b)
		if err != nil {
			return nil, err
		}
		if err := apply(again); err != nil {
			return nil, err
		}
	}
	return kept, nil
}

// blendFeatures finds the chamfer and fillet features that own a blend face next to a moved face.
func (r *Runner) blendFeatures(ctx context.Context, body string, offset sc.Command) ([]blendFeature, error) {
	faces, err := r.eng.Faces(ctx, body)
	if err != nil {
		return nil, err
	}
	points, _ := offset.Params["faces"].([][]float64)
	var moved []string
	for _, p := range points {
		for _, f := range faces {
			if f.Point[0] == p[0] && f.Point[1] == p[1] && f.Point[2] == p[2] {
				moved = append(moved, f.Name)
			}
		}
	}
	var ids []int
	for _, f := range faces {
		id, ok := blendOwner(f.Name)
		if !ok || slices.Contains(ids, id) {
			continue
		}
		for _, m := range moved {
			if touchesBlend(f.Name, m) {
				ids = append(ids, id)
				break
			}
		}
	}
	if len(ids) == 0 {
		return nil, fmt.Errorf("no blend face is next to the moved faces of %s", body)
	}
	slices.Sort(ids)
	listed, err := r.featureList(ctx)
	if err != nil {
		return nil, err
	}
	var out []blendFeature
	for _, id := range ids {
		b, err := r.inspectBlend(ctx, listed[id])
		if err != nil {
			return nil, err
		}
		b.id = id
		out = append(out, b)
	}
	return out, nil
}

func (r *Runner) featureList(ctx context.Context) (map[int]string, error) {
	reply, err := r.eng.Apply(ctx, sc.Command{ID: "document.inspect", Params: map[string]any{"timeline": true}})
	if err != nil {
		return nil, err
	}
	var doc struct {
		Timeline []struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
		} `json:"timeline"`
	}
	if err := json.Unmarshal(reply.Raw, &doc); err != nil {
		return nil, err
	}
	out := map[int]string{}
	for _, f := range doc.Timeline {
		out[f.ID] = f.Name
	}
	return out, nil
}

func (r *Runner) inspectBlend(ctx context.Context, name string) (blendFeature, error) {
	reply, err := r.eng.Apply(ctx, sc.Command{ID: "timeline.inspect", Params: map[string]any{"feature": name}})
	if err != nil {
		return blendFeature{}, err
	}
	var doc struct {
		Type       string         `json:"type"`
		Definition map[string]any `json:"definition"`
		PickNames  struct {
			EdgeNames []string `json:"edge_names"`
		} `json:"pick_names"`
	}
	if err := json.Unmarshal(reply.Raw, &doc); err != nil {
		return blendFeature{}, err
	}
	kind := strings.ToLower(doc.Type)
	switch {
	case strings.Contains(kind, "fillet"):
		doc.Type = "FilletFeature"
	case strings.Contains(kind, "chamfer"):
		doc.Type = "ChamferFeature"
	default:
		return blendFeature{}, fmt.Errorf("feature %s next to the moved faces is a %s, not a fillet or chamfer", name, doc.Type)
	}
	if len(doc.PickNames.EdgeNames) == 0 {
		return blendFeature{}, fmt.Errorf("feature %s records no edge names", name)
	}
	return blendFeature{name: name, typ: doc.Type, def: doc.Definition, edges: doc.PickNames.EdgeNames}, nil
}

var blendKeys = map[string][]string{
	"FilletFeature":  {"radius", "tangent_chain", "type", "corner"},
	"ChamferFeature": {"distance", "distance2", "angle", "flip", "tangent_chain"},
}

// baseName strips the marks a feature collected in earlier lifts.
func baseName(name string) string {
	if i := strings.Index(name, " (re-applied)"); i >= 0 {
		return name[:i]
	}
	if i := strings.Index(name, " (suppressed: re-applied"); i >= 0 {
		return name[:i]
	}
	return name
}

// reapply builds the command that makes the blend feature again on the edges that carry its recorded names.
func (r *Runner) reapply(ctx context.Context, body string, b blendFeature) (sc.Command, error) {
	built, err := r.eng.Edges(ctx, body)
	if err != nil {
		return sc.Command{}, err
	}
	var picks []map[string]any
	for _, want := range b.edges {
		found := -1
		for _, e := range built {
			if e.Name == want {
				if found >= 0 {
					return sc.Command{}, fmt.Errorf("edge name %q is not unique after the face edit", want)
				}
				found = e.Index
			}
		}
		if found < 0 {
			return sc.Command{}, fmt.Errorf("edge %q of %s does not exist after the face edit", want, b.name)
		}
		picks = append(picks, map[string]any{"body": body, "index": found})
	}
	params := map[string]any{"body": body, "edges": picks, "name": baseName(b.name) + " (re-applied)"}
	for _, key := range blendKeys[b.typ] {
		if v, ok := b.def[key]; ok {
			params[key] = v
		}
	}
	id := "solid.fillet"
	if b.typ == "ChamferFeature" {
		id = "solid.chamfer"
	}
	return sc.Command{ID: id, Params: params}, nil
}
