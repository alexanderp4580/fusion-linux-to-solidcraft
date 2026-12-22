package runner

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"slices"
	"testing"

	"fusionexport/converter/internal/report"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
	"fusionexport/converter/internal/translate"
)

type mismatchEngine struct {
	Engine
	refuse bool
}

func (*mismatchEngine) Checkpoint(context.Context) (int, error)  { return 1, nil }
func (*mismatchEngine) Forget(context.Context, int) error        { return nil }
func (*mismatchEngine) Restore(context.Context, int, bool) error { return nil }
func (*mismatchEngine) BodyNames(context.Context) ([]string, error) {
	return nil, nil
}
func (*mismatchEngine) Measure(context.Context, []string) ([]sc.Measurement, error) {
	return nil, nil
}

func (e *mismatchEngine) Apply(_ context.Context, c sc.Command) (sc.Reply, error) {
	if e.refuse && c.ID == "solid.combine" {
		return sc.Reply{}, errors.New("cannot combine")
	}
	return sc.Reply{Raw: json.RawMessage(`{}`)}, nil
}

func combineStep(index int) map[string]any {
	body := func(name string) map[string]any { return map[string]any{"body": map[string]any{"name": name}} }
	return map[string]any{"index": index, "name": "Combine", "entity": "CombineFeature",
		"bodies_after": []any{map[string]any{"name": "A", "solid": true}},
		"x": map[string]any{"inputs": map[string]any{"targetBody": body("A"),
			"toolBodies": map[string]any{"items": []any{body("B")}}}},
		"operation": timeline.OpJoin}
}

func keepGoingRun(t *testing.T, engine Engine, keepGoing bool) (report.Report, []sc.Command, error) {
	t.Helper()
	raw, err := json.Marshal(map[string]any{"name": "d", "schema": timeline.SchemaVersion, "units": "mm",
		"marker_position": 3, "timeline_count": 3, "timeline": []any{combineStep(0),
			map[string]any{"index": 1, "name": "Odd", "entity": "Odd"}, combineStep(2)}})
	if err != nil {
		t.Fatal(err)
	}
	design, err := timeline.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	return New(engine, translate.NewRegistry(), log, Options{StopAfter: -1, KeepGoing: keepGoing}).Run(context.Background(), design)
}

func verdicts(rep report.Report) []report.Verdict {
	out := make([]report.Verdict, len(rep.Steps))
	for i, s := range rep.Steps {
		out[i] = s.Verdict
	}
	return out
}

func combines(commands []sc.Command) int {
	n := 0
	for _, c := range commands {
		if c.ID == "solid.combine" {
			n++
		}
	}
	return n
}

func TestKeepGoingAppliesEveryStepThatDoesNotMatch(t *testing.T) {
	rep, script, err := keepGoingRun(t, &mismatchEngine{}, true)

	want := []report.Verdict{report.Forced, report.Unsupported, report.Forced}
	if got := verdicts(rep); !slices.Equal(got, want) {
		t.Fatalf("verdicts = %v, want %v", got, want)
	}
	if combines(script) != 2 || !errors.Is(err, ErrStepFailed) || rep.Result != report.Failed {
		t.Fatalf("combines = %d, err = %v, result = %v", combines(script), err, rep.Result)
	}
}

func TestKeepGoingSkipsOnlyAStepSolidCraftRefuses(t *testing.T) {
	rep, script, _ := keepGoingRun(t, &mismatchEngine{refuse: true}, true)

	want := []report.Verdict{report.Failed, report.Unsupported, report.Failed}
	if got := verdicts(rep); !slices.Equal(got, want) || combines(script) != 0 {
		t.Fatalf("verdicts = %v, combines = %d", got, combines(script))
	}
}

func TestAStrictRunStillStopsAtTheFirstMismatch(t *testing.T) {
	rep, _, _ := keepGoingRun(t, &mismatchEngine{}, false)

	want := []report.Verdict{report.Failed, report.NotReached, report.NotReached}
	if got := verdicts(rep); !slices.Equal(got, want) {
		t.Fatalf("verdicts = %v, want %v", got, want)
	}
}
