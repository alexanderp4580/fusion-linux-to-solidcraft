package translate

import (
	"context"
	"fmt"
	"slices"

	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
)

type combine struct{}

func (combine) Entity() string { return "CombineFeature" }

// A join with several tools is the same shape in any order, but SolidCraft's boolean refuses some orders.
// The candidates are the recorded order and the reverse, each as one command and as one command per tool.
func (combine) Translate(_ context.Context, w World, s timeline.Step) (Plan, error) {
	c, err := s.Combine()
	if err != nil {
		return Plan{}, err
	}
	op, ok := extrudeOperations[c.Operation]
	if !ok || op == "new" {
		return Plan{}, unsupported(s, fmt.Sprintf("combine operation %q", c.Operation))
	}
	tools := c.Tools()
	reversed := slices.Clone(tools)
	slices.Reverse(reversed)
	orders := [][]string{tools}
	if len(tools) > 1 {
		orders = append(orders, reversed)
	}
	if name, ok := unionUnderNewName(w, s, c, op); ok {
		return keepTargetPlan(s.Name, c, name), nil
	}
	var plan Plan
	for _, order := range orders {
		plan.Candidates = append(plan.Candidates,
			Candidate{Label: fmt.Sprintf("combine %v into %s, %s, one command", order, c.Target(), op),
				Commands: []sc.Command{combineCommand(s.Name, c, order, op)}})
	}
	if len(tools) > 1 {
		for _, order := range orders {
			var cmds []sc.Command
			for _, tool := range order {
				cmds = append(cmds, combineCommand(s.Name, c, []string{tool}, op))
			}
			plan.Candidates = append(plan.Candidates,
				Candidate{Label: fmt.Sprintf("combine %v into %s, %s, one command per tool", order, c.Target(), op), Commands: cmds})
		}
	}
	return plan, nil
}

func combineCommand(name string, c timeline.Combine, tools []string, op string) sc.Command {
	return cmd("solid.combine", map[string]any{"target": c.Target(), "tools": tools, "operation": op, "keep_tools": c.KeepTools, "name": name})
}

// Fusion's join into a new component leaves the target in place and records the union under another name.
func unionUnderNewName(w World, s timeline.Step, c timeline.Combine, op string) (string, bool) {
	if op != "join" || c.KeepTools {
		return "", false
	}
	created, _ := timeline.Delta(w.Recorded(), s.BodiesAfter)
	survives := slices.ContainsFunc(s.BodiesAfter, func(b timeline.Body) bool { return b.Name == c.Target() })
	if len(created) != 1 || !survives {
		return "", false
	}
	return created[0], true
}

func keepTargetPlan(step string, c timeline.Combine, name string) Plan {
	tools := c.Tools()
	base, rest := tools[0], tools[1:]
	var cmds []sc.Command
	if len(rest) > 0 {
		cmds = append(cmds, cmd("solid.combine", map[string]any{"target": base, "tools": rest, "operation": "join", "keep_tools": false, "name": step}))
	}
	cmds = append(cmds,
		cmd("solid.combine", map[string]any{"target": base, "tools": []string{c.Target()}, "operation": "join", "keep_tools": true, "name": step}),
		cmd("body.rename", map[string]any{"body": base, "name": name}))
	return Plan{Candidates: []Candidate{{Label: fmt.Sprintf("join %s into %v, keep %s, name it %s", c.Target(), tools, c.Target(), name), Commands: cmds}}}
}
