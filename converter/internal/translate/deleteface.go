package translate

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"fusionexport/converter/internal/identity"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
)

type deleteFace struct{}

func (deleteFace) Entity() string { return "DeleteFaceFeature" }

func (deleteFace) Translate(ctx context.Context, w World, s timeline.Step) (Plan, error) {
	fc, err := s.DeleteFace()
	if err != nil {
		return Plan{}, err
	}
	var points [][]float64
	bodies := map[string]bool{}
	deleted := map[string][]sc.Face{}
	for key, before := range fc.Before {
		gone := identity.Vanished(before, fc.After[key])
		if len(gone) == 0 {
			continue
		}
		body := key[strings.LastIndex(key, "/")+1:]
		bodies[body] = true
		built, err := w.Faces(ctx, body)
		if err != nil {
			return Plan{}, err
		}
		picks, err := identity.MatchFaces(gone, built)
		if err != nil {
			return Plan{}, fmt.Errorf("step %d %s (%s): deleted face of %s: %w", s.Index, s.Name, s.Entity, body, err)
		}
		points = append(points, facePoints(built, picks)...)
		for _, group := range picks {
			for _, idx := range group {
				for _, f := range built {
					if f.Index == idx {
						deleted[body] = append(deleted[body], f)
					}
				}
			}
		}
	}
	if len(points) == 0 {
		return Plan{}, unsupported(s, "no face vanished between the recorded before and after states")
	}
	params := map[string]any{"faces": points, "heal": true, "grow": false, "name": s.Name}
	if len(bodies) == 1 {
		for body := range bodies {
			params["body"] = body
		}
	}
	plan := single(fmt.Sprintf("delete %d vanished faces with heal", len(points)), cmd("face.delete", params))
	if cand, ok := suppressCandidate(ctx, w, s, deleted); ok {
		plan.Candidates = append(plan.Candidates, cand)
	}
	return plan, nil
}

// featureFace matches the feature id that SolidCraft puts at the start of a face name.
var featureFace = regexp.MustCompile(`^F(\d+):`)

// suppressCandidate is the same shape when every face a feature made is deleted: Fusion's Delete Face then undoes that feature,
// and suppressing it in the timeline does the same. SolidCraft's face.delete refuses part of such deletions (a chamfer cone next to a cylinder).
func suppressCandidate(ctx context.Context, w World, s timeline.Step, deleted map[string][]sc.Face) (Candidate, bool) {
	var names []string
	for body, faces := range deleted {
		built, err := w.Faces(ctx, body)
		if err != nil {
			return Candidate{}, false
		}
		made := map[int]int{}
		for _, f := range built {
			if m := featureFace.FindStringSubmatch(f.Name); m != nil {
				id, _ := strconv.Atoi(m[1])
				made[id]++
			}
		}
		gone := map[int]int{}
		for _, f := range faces {
			m := featureFace.FindStringSubmatch(f.Name)
			if m == nil {
				return Candidate{}, false
			}
			id, _ := strconv.Atoi(m[1])
			gone[id]++
		}
		for id, n := range gone {
			if made[id] != n {
				return Candidate{}, false
			}
			name, err := w.FeatureName(ctx, id)
			if err != nil || name == "" {
				return Candidate{}, false
			}
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return Candidate{Label: fmt.Sprintf("suppress %v: every face of these features is deleted", names),
		Commands: []sc.Command{cmd("timeline.suppress", map[string]any{"features": names, "suppressed": true})}}, len(names) > 0
}
