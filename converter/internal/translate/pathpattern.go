package translate

import (
	"context"
	"fmt"
	"slices"

	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
)

type pathPattern struct{}

func (pathPattern) Entity() string { return "PathPatternFeature" }

func (pathPattern) Translate(_ context.Context, w World, s timeline.Step) (Plan, error) {
	p, err := s.PathPattern()
	if err != nil {
		return Plan{}, err
	}
	if !p.ByExtent() || p.Symmetric() || p.AlongPath() {
		return Plan{}, unsupported(s, "path pattern that is not an extent of equal copies")
	}
	sketchName, path, err := pathCurves(w, s, p)
	if err != nil {
		return Plan{}, err
	}
	created, _ := timeline.Delta(w.Recorded(), s.BodiesAfter)
	names, skip, err := instances(s, created, p.Count())
	if err != nil {
		return Plan{}, err
	}
	base := map[string]any{"bodies": p.Bodies(), "body_names": names, "count": p.CountExpression(), "distance": p.Distance(),
		"path_sketch": sketchName, "path": path, "name": s.Name}
	if len(skip) > 0 {
		base["skip"] = skip
	}
	var plan Plan
	// SolidCraft may walk the path the other way round, so the start point has more than one reading.
	for _, start := range []float64{p.Start(), 1 - p.Start()} {
		for _, flip := range []bool{p.Flipped(), !p.Flipped()} {
			params := cloneParams(base)
			params["start_fraction"], params["flip"] = start, flip
			label := fmt.Sprintf("pattern %v along %s from %g, flip %t", p.Bodies(), sketchName, start, flip)
			plan.Candidates = append(plan.Candidates, Candidate{Label: label, Commands: []sc.Command{cmd("solid.pattern.path", params)}})
		}
	}
	return plan, nil
}

func pathCurves(w World, s timeline.Step, p timeline.PathPattern) (string, []string, error) {
	sketchName := p.Path()[0].Sketch
	var ids []string
	for _, c := range p.Path() {
		if c.Sketch != sketchName {
			return "", nil, unsupported(s, "path across more than one sketch")
		}
		id, err := recordedCurve(w, s, sketchName, c.Token, "x.props.path")
		if err != nil {
			return "", nil, err
		}
		ids = append(ids, id)
	}
	return sketchName, ids, nil
}

// instances reads which copies Fusion made from its body numbers: instance n has the n-th number after the original.
// SolidCraft wants a name for every instance, skipped ones included.
func instances(s timeline.Step, created []string, count int) (names []string, skip []int, err error) {
	if len(created) == 0 {
		return nil, nil, unsupported(s, "path pattern created no recorded body")
	}
	sorted := slices.SortedFunc(slices.Values(created), byBodyNumber)
	first := bodyNumber(sorted[0])
	present := map[int]bool{}
	for _, n := range sorted {
		present[bodyNumber(n)-first+2] = true
	}
	for i := 2; i <= count; i++ {
		names = append(names, fmt.Sprintf("Body%d", first+i-2))
		if !present[i] {
			skip = append(skip, i)
		}
	}
	if len(skip)+len(sorted) != count-1 {
		return nil, nil, unsupported(s, fmt.Sprintf("path pattern of %d with copies %v", count, sorted))
	}
	return names, skip, nil
}
