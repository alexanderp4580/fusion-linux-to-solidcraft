package translate

import (
	"context"
	"fmt"

	"fusionexport/converter/internal/identity"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
)

type offsetFaces struct{}

func (offsetFaces) Entity() string { return "OffsetFacesFeature" }

func (offsetFaces) Translate(ctx context.Context, w World, s timeline.Step) (Plan, error) {
	o, err := s.OffsetFaces()
	if err != nil {
		return Plan{}, err
	}
	recorded := o.Faces()
	body := recorded[0].Body
	for _, f := range recorded {
		if f.Body != body {
			return Plan{}, unsupported(s, "offset faces on more than one body")
		}
	}
	built, err := w.Faces(ctx, body)
	if err != nil {
		return Plan{}, err
	}
	picks, err := identity.MatchFaces(recorded, built)
	if err != nil {
		return Plan{}, fmt.Errorf("step %d %s (%s): %w", s.Index, s.Name, s.Entity, err)
	}
	points := facePoints(built, picks)
	params := map[string]any{"faces": points, "distance": o.Distance.Expression, "body": body, "name": s.Name}
	plan := single(fmt.Sprintf("offset %d faces of %s by matched face points", len(points), body), cmd("solid.offset_face", params))
	plan.Candidates = append(plan.Candidates, Candidate{Label: fmt.Sprintf("lift the blends off %d faces of %s, offset them, re-apply the blends", len(points), body),
		Commands: []sc.Command{cmd("solid.offset_face", params)}, Lift: true})
	if len(points) == 1 {
		pull := map[string]any{"face": points[0], "distance": o.Distance.Expression, "body": body}
		plan.Candidates = append(plan.Candidates, Candidate{Label: fmt.Sprintf("press-pull one face of %s", body), Commands: []sc.Command{cmd("solid.press_pull", pull)}})
	}
	return plan, nil
}
