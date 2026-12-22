package runner

import (
	"context"
	"encoding/json"
	"testing"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
	"fusionexport/converter/internal/translate"
)

type patternEngine struct {
	Engine
	applied []sc.Command
	made    bool
}

func (*patternEngine) Checkpoint(context.Context) (int, error) { return 1, nil }
func (*patternEngine) Forget(context.Context, int) error       { return nil }
func (*patternEngine) Restore(context.Context, int, bool) error {
	return nil
}

func (e *patternEngine) Apply(_ context.Context, c sc.Command) (sc.Reply, error) {
	e.applied = append(e.applied, c)
	if c.ID == "sketch.pattern.rectangular" {
		e.made = true
	}
	if c.ID == "sketch.inspect" && e.made {
		return sc.Reply{Raw: json.RawMessage(`{"curves":[{"id":"l1","type":"line","construction":false,"start_at":[0,5],"end_at":[10,5]}]}`)}, nil
	}
	return sc.Reply{Raw: json.RawMessage(`{"curves":[]}`)}, nil
}

func TestGeneratedCurveTakesFusionsConstructionFlag(t *testing.T) {
	record := timeline.SketchRecord{Name: "Front", Curves: []timeline.Curve{
		{Type: "line", Token: "copy", Construction: true, Start: &geom.Vec2{0, 5}, End: &geom.Vec2{10, 5}},
	}}
	generator := translate.Generator{Name: "pattern", Makes: []string{"copy"}, Variants: func(map[string]string) []sc.Command {
		return []sc.Command{{ID: "sketch.pattern.rectangular"}}
	}}
	engine := &patternEngine{}
	st := &state{}

	err := New(engine, nil, nil, Options{}).runGenerator(context.Background(), st, record, generator, map[string]string{}, map[string]string{}, map[string]bool{})
	if err != nil {
		t.Fatal(err)
	}
	last := st.applied[len(st.applied)-1]
	if last.ID != "sketch.construction" || last.Params["value"] != true {
		t.Fatalf("last command = %s, want sketch.construction with value true", last)
	}
	if ids, _ := last.Params["curves"].([]string); len(ids) != 1 || ids[0] != "l1" {
		t.Errorf("curves = %v, want [l1]", last.Params["curves"])
	}
}

func TestCurveCheckRejectsAWrongConstructionFlag(t *testing.T) {
	curve := timeline.Curve{Type: "line", Construction: true, Start: &geom.Vec2{0, 0}, End: &geom.Vec2{1, 0}}
	built := solvedCurve{ID: "f0", Type: "line", StartAt: &geom.Vec2{0, 0}, EndAt: &geom.Vec2{1, 0}}

	if diffs := compareCurve("Front", "f0", curve, built); len(diffs) != 1 {
		t.Fatalf("diffs = %v, want one construction difference", diffs)
	}
}
