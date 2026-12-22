package translate

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"fusionexport/converter/internal/timeline"
)

type mirror struct{}

func (mirror) Entity() string { return "MirrorFeature" }

func (mirror) Translate(_ context.Context, w World, s timeline.Step) (Plan, error) {
	m, err := s.Mirror()
	if err != nil {
		return Plan{}, err
	}
	if m.Combine() {
		return Plan{}, unsupported(s, "mirror that joins the copy to the original")
	}
	sources := slices.SortedFunc(slices.Values(m.Bodies()), byBodyNumber)
	created, _ := timeline.Delta(w.Recorded(), s.BodiesAfter)
	if len(created) != len(sources) {
		return Plan{}, unsupported(s, fmt.Sprintf("mirror of %d bodies created %d recorded bodies", len(sources), len(created)))
	}
	// Fusion numbers the copies by the originals' body numbers, SolidCraft names them in input order.
	slices.SortFunc(created, byBodyNumber)
	origin, normal := m.Plane()
	params := map[string]any{"bodies": sources, "body_names": created, "combine": false, "name": s.Name,
		"plane": map[string]any{"origin": origin, "normal": normal}}
	return single(fmt.Sprintf("mirror %d bodies", len(sources)), cmd("solid.mirror", params)), nil
}

func byBodyNumber(a, b string) int {
	return bodyNumber(a) - bodyNumber(b)
}

func bodyNumber(name string) int {
	n, _ := strconv.Atoi(strings.TrimPrefix(name, "Body"))
	return n
}
