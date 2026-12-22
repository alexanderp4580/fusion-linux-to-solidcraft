package translate

import (
	"context"
	"fmt"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/timeline"
)

type shell struct{}

func (shell) Entity() string { return "ShellFeature" }

func (shell) Translate(_ context.Context, _ World, s timeline.Step) (Plan, error) {
	sh, err := s.Shell()
	if err != nil {
		return Plan{}, err
	}
	faces := sh.Faces()
	body := faces[0].Body
	points := make([]geom.Vec3, len(faces))
	for i, f := range faces {
		if f.Body != body {
			return Plan{}, unsupported(s, "shell on more than one body")
		}
		points[i] = f.Point
	}
	direction, ok := sh.Direction()
	if !ok {
		return Plan{}, unsupported(s, "shell thickness on both sides")
	}
	params := map[string]any{"faces": points, "thickness": sh.Thickness.Expression, "direction": direction,
		"tangent_chain": sh.TangentChain(), "body": body, "name": s.Name}
	return single(fmt.Sprintf("shell %s %s, %d faces open", body, direction, len(points)), cmd("solid.shell", params)), nil
}
