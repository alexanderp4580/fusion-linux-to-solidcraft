package translate

import (
	"context"
	"fmt"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
)

type loft struct{}

func (loft) Entity() string { return "LoftFeature" }

const (
	sectionAreaAbs = 1e-3
	sectionAreaRel = 1e-4
)

func (loft) Translate(ctx context.Context, w World, s timeline.Step) (Plan, error) {
	lf, err := s.Loft()
	if err != nil {
		return Plan{}, err
	}
	op, ok := extrudeOperations[lf.Operation]
	if !ok {
		return Plan{}, unsupported(s, fmt.Sprintf("loft operation %q", lf.Operation))
	}
	var sections []map[string]any
	for _, item := range lf.X.Props.Sections.Items {
		section := item.Entity
		if section.Kind != "profile" {
			return Plan{}, unsupported(s, "a loft section that is a "+section.Kind)
		}
		regions, err := w.Profiles(ctx, section.Sketch)
		if err != nil {
			return Plan{}, err
		}
		pick, ok := onlyRegionOfArea(regions, section.Area)
		if !ok {
			return Plan{}, unsupported(s, fmt.Sprintf("no single region of %s has area %.3f mm2", section.Sketch, section.Area))
		}
		sections = append(sections, map[string]any{"sketch": section.Sketch, "profiles": []int{pick}})
	}
	params := map[string]any{"sections": sections, "operation": op, "name": s.Name}
	created, changed := timeline.Delta(w.Recorded(), s.BodiesAfter)
	if err := nameTargets(s, op, params, w.Recorded(), created, changed); err != nil {
		return Plan{}, err
	}
	return single(fmt.Sprintf("loft %d sections, %s", len(sections), op), cmd("solid.loft", params)), nil
}

func onlyRegionOfArea(regions []sc.Profile, area float64) (int, bool) {
	var fits []int
	for _, r := range regions {
		if geom.Within(r.Area, area, sectionAreaAbs, sectionAreaRel) {
			fits = append(fits, r.Index)
		}
	}
	if len(fits) != 1 {
		return 0, false
	}
	return fits[0], true
}
