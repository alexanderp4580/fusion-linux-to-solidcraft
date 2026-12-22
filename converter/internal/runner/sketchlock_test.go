package runner

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
	"fusionexport/converter/internal/translate"
)

type lockEngine struct {
	Engine
	applied []sc.Command
	locked  bool
}

func (*lockEngine) Checkpoint(context.Context) (int, error)  { return 1, nil }
func (*lockEngine) Forget(context.Context, int) error        { return nil }
func (*lockEngine) Restore(context.Context, int, bool) error { return nil }

func (e *lockEngine) Apply(_ context.Context, c sc.Command) (sc.Reply, error) {
	if c.ID == "sketch.offset" {
		return sc.Reply{}, errors.New("cannot offset")
	}
	e.applied = append(e.applied, c)
	if c.ID == "sketch.constraint.fix" {
		e.locked = true
	}
	if c.ID == "sketch.inspect" && !e.locked {
		return sc.Reply{Raw: json.RawMessage(`{"fully_constrained":false,"curves":[{"id":"f0","fully_constrained":false},{"id":"f1","fully_constrained":true}],"points":[{"id":"f0.start","fully_constrained":false},{"id":"origin","fully_constrained":true}]}`)}, nil
	}
	return sc.Reply{Raw: json.RawMessage(`{"fully_constrained":true,"curves":[],"points":[]}`)}, nil
}

func ids(commands []sc.Command) []string {
	out := make([]string, len(commands))
	for i, c := range commands {
		out[i] = c.ID
	}
	return out
}

func TestLooseGeometryIsLockedBeforeTheSketchIsFinished(t *testing.T) {
	engine, st := &lockEngine{}, &state{}
	candidate := translate.Candidate{LockSketch: "Front", Commands: []sc.Command{{ID: "sketch.create"}, {ID: "sketch.finish"}}}

	if err := New(engine, nil, nil, Options{}).applyCandidate(context.Background(), st, candidate, map[string]bool{}); err != nil {
		t.Fatal(err)
	}

	applied := ids(st.applied)
	if want := []string{"sketch.create", "sketch.constraint.fix", "sketch.finish"}; !slices.Equal(applied, want) {
		t.Fatalf("applied = %v, want %v", applied, want)
	}
	if got, _ := st.applied[1].Params["entities"].([]string); !slices.Equal(got, []string{"f0", "f0.start"}) {
		t.Errorf("locked = %v, want the loose curve and point", got)
	}
	if !strings.Contains(st.planNote, "2 loose curves and points locked") {
		t.Errorf("note = %q", st.planNote)
	}
}

func TestSketchThatFusionLeavesLooseIsNotLocked(t *testing.T) {
	engine, st := &lockEngine{}, &state{}
	candidate := translate.Candidate{Commands: []sc.Command{{ID: "sketch.create"}, {ID: "sketch.finish"}}}

	if err := New(engine, nil, nil, Options{}).applyCandidate(context.Background(), st, candidate, map[string]bool{}); err != nil {
		t.Fatal(err)
	}

	if engine.locked {
		t.Error("geometry was locked")
	}
}

func TestCurvesOfAFailedGeneratorAreDrawnAndLocked(t *testing.T) {
	engine, st := &lockEngine{locked: true}, &state{}
	plan := &translate.SketchPlan{Rec: timeline.SketchRecord{Name: "Front", Curves: []timeline.Curve{{Token: "copy", Type: "line"}}},
		Create: sc.Command{ID: "sketch.create"}, Generators: []translate.Generator{{Name: "offset of 1 curves", Makes: []string{"copy"},
			Variants: func(map[string]string) []sc.Command { return []sc.Command{{ID: "sketch.offset"}} },
			Drawn:    &translate.Drawn{Commands: []sc.Command{{ID: "sketch.line"}}, Curves: map[string]string{"copy": "f0"}}}}}

	err := New(engine, nil, nil, Options{}).runOrDraw(context.Background(), st, plan.Rec, plan.Generators[0], map[string]string{}, map[string]string{}, map[string]bool{})
	if err != nil {
		t.Fatal(err)
	}

	if applied := ids(st.applied); !slices.Equal(applied, []string{"sketch.line"}) {
		t.Errorf("applied = %v", applied)
	}
	if len(st.drawn) != 1 || !strings.HasPrefix(st.drawn[0], "offset of 1 curves") {
		t.Errorf("drawn = %v", st.drawn)
	}
}
