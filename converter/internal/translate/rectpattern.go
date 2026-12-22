package translate

import (
	"context"
	"fmt"
	"strconv"

	"fusionexport/converter/internal/timeline"
)

type rectangularPattern struct{}

func (rectangularPattern) Entity() string { return "RectangularPatternFeature" }

func (rectangularPattern) Translate(_ context.Context, _ World, s timeline.Step) (Plan, error) {
	p, err := s.RectangularPattern()
	if err != nil {
		return Plan{}, err
	}
	if !p.ByExtent() || p.Symmetric() {
		return Plan{}, unsupported(s, "rectangular pattern that is not a one-sided extent")
	}
	params := map[string]any{"features": p.Features(), "name": s.Name}
	for i, d := range p.Directions() {
		if d.Count == "1" {
			continue
		}
		n := strconv.Itoa(i + 1)
		params["dir"+n], params["count"+n], params["extent"+n], params["distance"+n] = d.Vector, d.Count, d.Extent, "count_extent"
	}
	label := fmt.Sprintf("pattern %v", p.Features())
	return single(label, cmd("solid.pattern.rectangular", params)), nil
}
