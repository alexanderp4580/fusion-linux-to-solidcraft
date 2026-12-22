package translate

import "fusionexport/converter/internal/timeline"

// joinToUnmerged ties drawn ends to the points of generated curves and splines, which SolidCraft keeps apart from them.
func (b *sketchBuild) joinToUnmerged(rec timeline.SketchRecord) {
	apart, drawn := map[string]bool{}, map[string]bool{}
	for _, c := range rec.Curves {
		for role, token := range c.PointTokens {
			if b.generated[c.Token] || freeFormed(c.Type) {
				apart[token] = true
			} else if id := b.curveID[c.Token]; id != "" {
				drawn[id+"."+role] = true
			}
		}
	}
	for _, c := range rec.Curves {
		id := b.curveID[c.Token]
		if b.generated[c.Token] || freeFormed(c.Type) || id == "" {
			continue
		}
		for _, role := range []string{"start", "end", "center"} {
			token := c.PointTokens[role]
			shared := b.pointID[token]
			if apart[token] && shared != "" && !drawn[shared] {
				b.relationCmds = append(b.relationCmds, cmd("sketch.constraint.coincident", map[string]any{"a": id + "." + role, "b": shared}))
				b.madeConstraints++
			}
		}
	}
}
