package translate

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"fusionexport/converter/internal/identity"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
)

type extrude struct{}

func (extrude) Entity() string { return "ExtrudeFeature" }

var extrudeOperations = map[timeline.Operation]string{
	timeline.OpJoin: "join", timeline.OpCut: "cut", timeline.OpCommon: "intersect", timeline.OpNew: "new",
}

func (extrude) Translate(ctx context.Context, w World, s timeline.Step) (Plan, error) {
	e, err := s.Extrude()
	if err != nil {
		if plan, ok := lostBoxProfile(w, s, e); ok {
			return plan, nil
		}
		return Plan{}, err
	}
	if err := supportedExtent(s, e); err != nil {
		return Plan{}, err
	}
	op, ok := extrudeOperations[e.Operation]
	if !ok {
		return Plan{}, unsupported(s, fmt.Sprintf("extrude operation %q", e.Operation))
	}
	if len(e.Profiles) == 0 {
		return extrudeFace(ctx, w, s, e, op)
	}
	groups := bySketch(e.Profiles)
	if len(groups) > 1 && op == "intersect" {
		return Plan{}, unsupported(s, "intersect with profiles from more than one sketch")
	}
	created, changed := timeline.Delta(w.Recorded(), s.BodiesAfter)
	if len(groups) == 1 && op == "new" && len(created) > 1 {
		return extrudeBodies(ctx, w, s, e, created)
	}
	return extrudeSketches(ctx, w, s, e, op, groups, created, changed)
}

func bySketch(profiles []timeline.ProfileRecord) [][]timeline.ProfileRecord {
	var groups [][]timeline.ProfileRecord
	for _, p := range profiles {
		i := slices.IndexFunc(groups, func(g []timeline.ProfileRecord) bool { return g[0].Sketch == p.Sketch })
		if i < 0 {
			groups = append(groups, []timeline.ProfileRecord{p})
			continue
		}
		groups[i] = append(groups[i], p)
	}
	return groups
}

func extrudeSketches(ctx context.Context, w World, s timeline.Step, e timeline.Extrude, op string, groups [][]timeline.ProfileRecord, created, changed []string) (Plan, error) {
	var commands []sc.Command
	var sketches []string
	count := 0
	for i, group := range groups {
		sketchName := group[0].Sketch
		picks, err := profilePicks(ctx, w, s, sketchName, group)
		if err != nil {
			return Plan{}, err
		}
		params := map[string]any{"sketch": sketchName, "profiles": picks, "distance": e.Distance.Expression,
			"operation": op, "exact_regions": true, "name": s.Name}
		if err := nameTargets(s, op, params, w.Recorded(), created, changed); err != nil {
			return Plan{}, err
		}
		if i > 0 {
			params["name"] = fmt.Sprintf("%s (%d)", s.Name, i+1)
			if op == "new" {
				delete(params, "body_name")
				delete(params, "touching")
				params["operation"], params["targets"] = "join", created
			}
		}
		applyExtent(params, e)
		commands = append(commands, cmd("solid.extrude", params))
		sketches = append(sketches, sketchName)
		count += len(picks)
	}
	label := fmt.Sprintf("extrude %d profiles of %s by index, %s", count, strings.Join(sketches, " and "), op)
	return single(label, commands...), nil
}

func supportedExtent(s timeline.Step, e timeline.Extrude) error {
	switch {
	case !e.Symmetric() && (e.ExtentType != "0" || e.ExtentDefinition != "DistanceExtentDefinition"):
		return unsupported(s, fmt.Sprintf("extent %s/%s", e.ExtentType, e.ExtentDefinition))
	case e.StartDefinition != "ProfilePlaneStartDefinition":
		return unsupported(s, "extrude start "+e.StartDefinition)
	case e.Taper.ValueMM != 0:
		return unsupported(s, "extrude taper "+e.Taper.Expression)
	}
	return nil
}

func applyExtent(params map[string]any, e timeline.Extrude) {
	if e.Symmetric() {
		params["direction"], params["convention"] = "symmetric", e.Convention()
	}
}

func nameTargets(s timeline.Step, op string, params map[string]any, recorded []timeline.Body, created, changed []string) error {
	if op == "new" {
		if len(created) != 1 {
			return unsupported(s, fmt.Sprintf("a new-body step created %d recorded bodies, expected 1", len(created)))
		}
		params["body_name"] = created[0]
		params["touching"] = "one_body"
		return nil
	}
	if len(created) != 0 {
		return unsupported(s, fmt.Sprintf("a %s step created recorded bodies %v", op, created))
	}
	if len(changed) == 0 {
		only := solidBodies(recorded)
		if len(only) != 1 {
			return unsupported(s, fmt.Sprintf("a %s step changed no recorded body and the design has %d solid bodies", op, len(only)))
		}
		changed = only
	}
	if op == "join" {
		if merged := absorbed(recorded, s.BodiesAfter); len(merged) > 0 {
			changed = append(changed, merged...)
			params["touching"] = "one_body"
		}
	}
	params["targets"] = changed
	return nil
}

func absorbed(recorded, after []timeline.Body) []string {
	var names []string
	for _, name := range solidBodies(recorded) {
		if !slices.ContainsFunc(after, func(b timeline.Body) bool { return b.Name == name }) {
			names = append(names, name)
		}
	}
	return names
}

func extrudeFace(ctx context.Context, w World, s timeline.Step, e timeline.Extrude, op string) (Plan, error) {
	created, changed := timeline.Delta(w.Recorded(), s.BodiesAfter)
	first, err := faceCandidate(ctx, w, s, e, op, e.ProfileFaces, created, changed)
	if err != nil {
		return Plan{}, err
	}
	plan := Plan{Candidates: []Candidate{first}}
	if other, ok := e.OtherProfileFace(); ok && op != "new" {
		both, err := faceCandidate(ctx, w, s, e, op, append(slices.Clone(e.ProfileFaces), other), created, changed)
		if err == nil {
			plan.Candidates = append(plan.Candidates, both)
		}
	}
	return plan, nil
}

func faceCandidate(ctx context.Context, w World, s timeline.Step, e timeline.Extrude, op string, profiles []timeline.ProfileFace, created, changed []string) (Candidate, error) {
	groups := byFaceBody(profiles)
	if len(groups) > 1 && op != "join" && op != "cut" {
		return Candidate{}, unsupported(s, "profile faces of more than one body")
	}
	var c Candidate
	var labels []string
	for i, group := range groups {
		body := group[0].Body
		points, names, err := matchProfileFaces(ctx, w, s, group)
		if err != nil {
			return Candidate{}, err
		}
		params := map[string]any{"face_body": body, "distance": e.Distance.Expression, "operation": op, "name": s.Name}
		if len(points) == 1 {
			params["face"] = points[0]
		} else {
			params["faces"] = points
		}
		if i > 0 {
			params["name"] = fmt.Sprintf("%s (%d)", s.Name, i+1)
		}
		if err := nameTargets(s, op, params, w.Recorded(), created, changed); err != nil {
			return Candidate{}, err
		}
		applyExtent(params, e)
		c.Commands = append(c.Commands, cmd("solid.extrude", params))
		labels = append(labels, fmt.Sprintf("%d body faces %v of %s", len(points), names, body))
	}
	c.Label = fmt.Sprintf("extrude %s, %s", strings.Join(labels, " and "), op)
	return c, nil
}

func byFaceBody(faces []timeline.ProfileFace) [][]timeline.ProfileFace {
	var groups [][]timeline.ProfileFace
	for _, f := range faces {
		i := slices.IndexFunc(groups, func(g []timeline.ProfileFace) bool { return g[0].Body == f.Body })
		if i < 0 {
			groups = append(groups, []timeline.ProfileFace{f})
			continue
		}
		groups[i] = append(groups[i], f)
	}
	return groups
}

func matchProfileFaces(ctx context.Context, w World, s timeline.Step, group []timeline.ProfileFace) ([][]float64, []string, error) {
	built, err := w.Faces(ctx, group[0].Body)
	if err != nil {
		return nil, nil, err
	}
	var points [][]float64
	var names []string
	for _, pf := range group {
		faces, err := identity.MatchPlaneFaces(pf.Point, pf.Normal, pf.Area, built)
		if err != nil {
			return nil, nil, fmt.Errorf("step %d %s (%s): profile face of %s: %w", s.Index, s.Name, s.Entity, pf.Body, err)
		}
		for _, face := range faces {
			points = append(points, face.Point[:])
			names = append(names, face.Name)
		}
	}
	return points, names, nil
}

// solidBodies lists the names of the solid bodies, the only possible target of a step that changed none of them.
func solidBodies(bodies []timeline.Body) []string {
	var names []string
	for _, b := range bodies {
		if b.Solid {
			names = append(names, b.Name)
		}
	}
	return names
}
