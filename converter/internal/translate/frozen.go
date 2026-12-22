package translate

import (
	"fmt"

	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
)

// Part is a solid file that holds the bodies a frozen step adds or removes.
type Part struct {
	Path   string
	Bodies []string
}

// Frozen is the geometry Fusion's step added to the target body and the geometry it removed.
type Frozen struct {
	Added   *Part
	Removed *Part
}

// FrozenCandidate joins the added solids into the target and cuts the removed ones out of it.
func FrozenCandidate(s timeline.Step, target string, f Frozen) (Candidate, bool) {
	if f.Added == nil && f.Removed == nil {
		return Candidate{}, false
	}
	var cmds []sc.Command
	if f.Added != nil {
		cmds = append(cmds, cmd("component.insert_design", map[string]any{"path": f.Added.Path}),
			cmd("solid.combine", map[string]any{"target": target, "tools": f.Added.Bodies, "operation": "join", "keep_tools": false, "name": s.Name}))
	}
	if f.Removed != nil {
		cmds = append(cmds, cmd("component.insert_design", map[string]any{"path": f.Removed.Path}),
			cmd("solid.combine", map[string]any{"target": target, "tools": f.Removed.Bodies, "operation": "cut", "keep_tools": false, "name": s.Name}))
	}
	return Candidate{Label: fmt.Sprintf("frozen: Fusion's own geometry of step %s joined into %s", s.Name, target), Commands: cmds, Frozen: true}, true
}
