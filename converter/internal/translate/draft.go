package translate

import (
	"context"
	"fmt"
	"slices"

	"fusionexport/converter/internal/identity"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
)

type draft struct{}

func (draft) Entity() string { return "DraftFeature" }

func (draft) Translate(ctx context.Context, w World, s timeline.Step) (Plan, error) {
	d, err := s.Draft()
	if err != nil {
		return Plan{}, err
	}
	recorded := d.Faces()
	body := recorded[0].Body
	otherBody := func(f timeline.FaceRecord) bool { return f.Body != body }
	if !d.OneAngle() || slices.ContainsFunc(recorded, otherBody) {
		return Plan{}, unsupported(s, "two-sided draft or faces of more than one body")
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
	origin, normal := d.Neutral()
	var plan Plan
	// Fusion records no pull side that SolidCraft's angle sign follows, so the gate decides.
	for _, lift := range []bool{false, true} {
		for _, angle := range []string{d.Angle(), "-(" + d.Angle() + ")"} {
			params := map[string]any{"faces": points, "angle": angle, "body": body, "name": s.Name,
				"neutral": map[string]any{"origin": origin, "normal": normal}}
			label := fmt.Sprintf("draft %d faces of %s by %s", len(points), body, angle)
			if lift {
				label = "lift the blends, " + label + ", re-apply the blends"
			}
			plan.Candidates = append(plan.Candidates, Candidate{Label: label, Commands: []sc.Command{cmd("solid.draft", params)}, Lift: lift})
		}
	}
	return plan, nil
}
