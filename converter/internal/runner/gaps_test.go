package runner

import (
	"testing"

	"fusionexport/converter/internal/report"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/translate"
)

func TestDimensionKeptOnlyAsDrivenIsAGap(t *testing.T) {
	asked := sc.Command{ID: "sketch.dimension", Params: map[string]any{"value": "width"}}
	kept := sc.Command{ID: "sketch.dimension", Params: map[string]any{"value": "width", "driven": true}}

	if gap := weakened(asked, kept); gap == "" {
		t.Fatal("a driven fallback must be a gap")
	}
	if gap := weakened(asked, asked); gap != "" {
		t.Fatalf("gap = %q for an unchanged command", gap)
	}
}

func TestEveryLossOfASketchIsListed(t *testing.T) {
	st := &state{refused: []string{"symmetry refused"}, drawn: []string{"offset drawn and locked"}, gaps: []string{"2 midpoint not converted"}}

	got := st.missing(translate.Candidate{Missing: []string{"1 projected curves not linked"}})

	if len(got) != 4 {
		t.Fatalf("missing = %v, want 4 entries", got)
	}
}

func TestDesignWithAnIncompleteStepIsNotASuccess(t *testing.T) {
	rep := report.Report{Steps: []report.StepRecord{{Verdict: report.Exact}, {Verdict: report.Incomplete}}}

	if got := resultOf(rep); got != report.Incomplete {
		t.Fatalf("result = %s, want incomplete", got)
	}
}
