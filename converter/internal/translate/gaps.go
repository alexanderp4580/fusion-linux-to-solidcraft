package translate

import (
	"fmt"
	"strings"

	"fusionexport/converter/internal/timeline"
)

func unlinked(rec timeline.SketchRecord) []string {
	n := 0
	for _, c := range rec.Curves {
		src, ok := rec.Sources[c.Token]
		if c.Reference && ok && src.Point != nil && src.Body != "" && (src.Kind == "BRepFace" || src.Kind == "BRepEdge") {
			n++
		}
	}
	if n == 0 {
		return nil
	}
	return []string{fmt.Sprintf("%d projected curves not linked", n)}
}

func (b *sketchBuild) gaps(rec timeline.SketchRecord) []string {
	gaps := unlinked(rec)
	if note := strings.TrimPrefix(b.skippedNote(), "; "); note != "" {
		gaps = append(gaps, note)
	}
	return gaps
}

func relationsLeftOut(rec timeline.SketchRecord) string {
	return fmt.Sprintf("all %d constraints and %d dimensions left out", len(rec.Constraints), len(rec.Dimensions))
}
