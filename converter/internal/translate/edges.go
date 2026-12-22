package translate

import (
	"context"
	"fmt"
	"slices"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/identity"
	"fusionexport/converter/internal/timeline"
)

// pickEdges resolves one edge set to one blend set per body, because SolidCraft blends one body per feature.
func pickEdges(ctx context.Context, w World, s timeline.Step, set timeline.EdgeSet, expression string) ([]blendSet, error) {
	if len(set.Refs) == 0 || len(set.Refs) != len(set.Points) {
		return nil, s.Missing("edge_sets.edge_refs", "edge records missing: extract the timeline again with the patched extractor")
	}
	var out []blendSet
	for _, part := range byBody(set) {
		body := part.Refs[0].Body
		indexes, err := selectedEdges(ctx, w, body, part)
		if err != nil {
			return nil, fmt.Errorf("step %d %s (%s): %w", s.Index, s.Name, s.Entity, err)
		}
		var edges []map[string]any
		for _, idx := range indexes {
			edges = append(edges, map[string]any{"body": body, "index": idx})
		}
		out = append(out, blendSet{body: body, expression: expression, edges: edges})
	}
	return out, nil
}

func byBody(set timeline.EdgeSet) []timeline.EdgeSet {
	var parts []timeline.EdgeSet
	for n, ref := range set.Refs {
		i := slices.IndexFunc(parts, func(p timeline.EdgeSet) bool { return p.Refs[0].Body == ref.Body })
		if i < 0 {
			parts = append(parts, timeline.EdgeSet{})
			i = len(parts) - 1
		}
		parts[i].Refs = append(parts[i].Refs, ref)
		parts[i].Points = append(parts[i].Points, set.Points[n])
	}
	return parts
}

// selectedEdges resolves the picked edges and the edges of the picked faces, each once.
func selectedEdges(ctx context.Context, w World, body string, set timeline.EdgeSet) ([]int, error) {
	var picked []timeline.EdgeRecord
	var out []int
	for i, ref := range set.Refs {
		if ref.Curve != "Plane" {
			picked = append(picked, ref)
			continue
		}
		indexes, err := faceEdges(ctx, w, body, set.Points[i])
		if err != nil {
			return nil, err
		}
		out = append(out, indexes...)
	}
	if len(picked) > 0 {
		groups, err := identity.ResolveEdges(ctx, w, body, picked)
		if err != nil {
			return nil, err
		}
		for _, group := range groups {
			out = append(out, group...)
		}
	}
	return unique(out), nil
}

func unique(in []int) []int {
	seen := map[int]bool{}
	return slices.DeleteFunc(in, func(i int) bool {
		was := seen[i]
		seen[i] = true
		return was
	})
}

type blendOp struct {
	command, verb, size string
}

type blendSet struct {
	body, expression string
	edges            []map[string]any
}

// blend makes one feature per edge set, and offers the sets in the other order because a later set sees the earlier blends.
func blend(ctx context.Context, w World, s timeline.Step, op blendOp, sets []blendSet, tangent bool) (Plan, error) {
	orders := [][]blendSet{sets}
	if len(sets) > 1 {
		reversed := slices.Clone(sets)
		slices.Reverse(reversed)
		orders = append(orders, reversed)
	}
	var plan Plan
	for _, order := range orders {
		c := Candidate{Label: blendLabel(op.verb, order)}
		for i, set := range order {
			params := map[string]any{"edges": set.edges, op.size: set.expression, "body": set.body, "tangent_chain": tangent, "name": s.Name}
			if i > 0 {
				points, err := midPoints(ctx, w, set)
				if err != nil {
					return Plan{}, err
				}
				params["edges"], params["name"] = points, fmt.Sprintf("%s (%d)", s.Name, i+1)
			}
			c.Commands = append(c.Commands, cmd(op.command, params))
		}
		plan.Candidates = append(plan.Candidates, c)
	}
	return plan, nil
}

func blendLabel(verb string, sets []blendSet) string {
	if len(sets) == 1 {
		return fmt.Sprintf("%s %d edges of %s by index", verb, len(sets[0].edges), sets[0].body)
	}
	return fmt.Sprintf("%s %d edge sets", verb, len(sets))
}

// midPoints names edges by place, because an earlier blend renumbers the edges of a body.
func midPoints(ctx context.Context, w World, set blendSet) ([]geom.Vec3, error) {
	built, err := w.Edges(ctx, set.body)
	if err != nil {
		return nil, err
	}
	mids := map[any]geom.Vec3{}
	for _, edge := range built {
		mids[edge.Index] = edge.Mid
	}
	points := make([]geom.Vec3, len(set.edges))
	for i, pick := range set.edges {
		points[i] = mids[pick["index"]]
	}
	return points, nil
}
