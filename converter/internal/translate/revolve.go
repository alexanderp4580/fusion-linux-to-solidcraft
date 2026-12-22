package translate

import (
	"context"
	"fmt"
	"slices"

	"fusionexport/converter/internal/identity"
	"fusionexport/converter/internal/timeline"
)

type revolve struct{}

func (revolve) Entity() string { return "RevolveFeature" }

func (revolve) Translate(ctx context.Context, w World, s timeline.Step) (Plan, error) {
	rv, err := s.Revolve()
	if err != nil {
		return Plan{}, err
	}
	op, ok := extrudeOperations[rv.Operation]
	if !ok {
		return Plan{}, unsupported(s, fmt.Sprintf("revolve operation %q", rv.Operation))
	}
	if extent := rv.X.Props.Extent; extent.Type != "AngleExtentDefinition" || extent.Symmetric {
		return Plan{}, unsupported(s, "revolve extent "+extent.Type+" or symmetric")
	}
	sketchName := rv.Profiles[0].Sketch
	for _, p := range rv.Profiles {
		if p.Sketch != sketchName {
			return Plan{}, unsupported(s, "profiles from more than one sketch")
		}
	}
	axis, err := revolveAxis(w, s, rv, sketchName)
	if err != nil {
		return Plan{}, err
	}
	picks, err := profilePicks(ctx, w, s, sketchName, rv.Profiles)
	if err != nil {
		return Plan{}, err
	}
	params := map[string]any{"sketch": sketchName, "profiles": picks, "axis": axis,
		"angle": rv.Angle(), "operation": op, "exact_regions": true, "name": s.Name}
	created, changed := timeline.Delta(w.Recorded(), s.BodiesAfter)
	if err := nameTargets(s, op, params, w.Recorded(), created, changed); err != nil {
		return Plan{}, err
	}
	label := fmt.Sprintf("revolve %d profiles of %s, %s", len(picks), sketchName, op)
	return single(label, cmd("solid.revolve", params)), nil
}

func revolveAxis(w World, s timeline.Step, rv timeline.Revolve, sketchName string) (any, error) {
	axis := rv.X.Props.Axis
	switch axis.Kind {
	case "construction_axis":
		return map[string]any{"origin": axis.Origin, "dir": axis.Direction}, nil
	case "sketch_entity":
		if axis.Sketch != sketchName {
			return nil, unsupported(s, "revolve axis in sketch "+axis.Sketch+", profiles in "+sketchName)
		}
		return recordedCurve(w, s, sketchName, axis.Token, "x.props.axis.token")
	}
	return nil, unsupported(s, "revolve axis "+axis.Kind)
}

func recordedCurve(w World, s timeline.Step, sketchName, token, field string) (string, error) {
	rec, ok := w.SketchRecord(sketchName)
	if !ok {
		return "", s.Missing(field, "sketch "+sketchName+" is not recorded")
	}
	i := slices.IndexFunc(rec.Curves, func(c timeline.Curve) bool { return c.Token == token })
	if i < 0 {
		return "", s.Missing(field, "no curve of sketch "+sketchName+" has the recorded token")
	}
	return w.CurveID(sketchName, i), nil
}

func profilePicks(ctx context.Context, w World, s timeline.Step, sketchName string, recorded []timeline.ProfileRecord) ([]int, error) {
	picks, err := matchRegions(ctx, w, s, sketchName, recorded)
	if err != nil {
		return nil, err
	}
	descending(picks)
	return picks, nil
}

// matchRegions returns the built region of each recorded profile, in recorded order.
func matchRegions(ctx context.Context, w World, s timeline.Step, sketchName string, recorded []timeline.ProfileRecord) ([]int, error) {
	regions, err := w.Profiles(ctx, sketchName)
	if err != nil {
		return nil, err
	}
	picks, err := identity.MatchProfiles(recorded, regions)
	if err != nil {
		return nil, fmt.Errorf("step %d %s (%s): %w", s.Index, s.Name, s.Entity, err)
	}
	return picks, nil
}

// SolidCraft builds different faces for another region order, and Fusion lists profiles in no stable order.
func descending(regions []int) {
	slices.Sort(regions)
	slices.Reverse(regions)
}
