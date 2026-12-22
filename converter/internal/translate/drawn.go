package translate

import (
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
)

// Drawn stands in for a generator: its curves at Fusion's coordinates, locked.
type Drawn struct {
	Commands []sc.Command
	Curves   map[string]string
	Points   map[string]string
}

func drawnCurves(s timeline.Step, rec timeline.SketchRecord, tokens []string) *Drawn {
	made := map[string]bool{}
	for _, t := range tokens {
		made[t] = true
	}
	b := newSketchBuild(rec)
	var ids []string
	for i, c := range rec.Curves {
		if !made[c.Token] || c.ZeroLength() {
			continue
		}
		if c.Type != "line" && c.Type != "circle" && c.Type != "arc" {
			return nil
		}
		if err := b.curve(s, i, c); err != nil {
			return nil
		}
		ids = append(ids, CurveID(i))
	}
	if len(ids) == 0 {
		return nil
	}
	lock := cmd("sketch.constraint.fix", map[string]any{"entities": ids, "fixed": true})
	return &Drawn{Commands: append(b.curveCmds, lock), Curves: b.curveID, Points: b.pointID}
}
