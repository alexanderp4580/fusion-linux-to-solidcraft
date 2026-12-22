package translate

import (
	"context"
	"fmt"

	"fusionexport/converter/internal/timeline"
)

type copyPaste struct{}

func (copyPaste) Entity() string { return "CopyPasteBody" }

func (copyPaste) Translate(_ context.Context, w World, s timeline.Step) (Plan, error) {
	c, err := s.CopyPaste()
	if err != nil {
		return Plan{}, err
	}
	created, changed := timeline.Delta(w.Recorded(), s.BodiesAfter)
	sources := c.Sources()
	if len(created) != len(sources) || len(changed) != 0 {
		return Plan{}, unsupported(s, fmt.Sprintf("%d sources made %d new and %d changed recorded bodies", len(sources), len(created), len(changed)))
	}
	params := map[string]any{"bodies": sources, "copy": true, "body_names": created, "name": s.Name}
	return single(fmt.Sprintf("copy %v in place as %v", sources, created), cmd("solid.move", params)), nil
}
