package translate

import (
	"context"
	"fmt"

	"fusionexport/converter/internal/timeline"
)

type move struct{}

func (move) Entity() string { return "MoveFeature" }

func (move) Translate(_ context.Context, _ World, s timeline.Step) (Plan, error) {
	m, err := s.Move()
	if err != nil {
		return Plan{}, err
	}
	if !m.OnlyBodies() {
		return Plan{}, unsupported(s, "the move selects something other than whole bodies")
	}
	params := map[string]any{"bodies": m.Bodies(), "matrix": m.MatrixMM(), "name": s.Name}
	return single(fmt.Sprintf("move %v by Fusion's matrix", m.Bodies()), cmd("solid.move", params)), nil
}
