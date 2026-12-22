package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"fusionexport/converter/internal/gate"
	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/report"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
	"fusionexport/converter/internal/translate"
)

const sketchTolerance = 5e-6

type solvedCurve struct {
	ID           string      `json:"id"`
	Type         string      `json:"type"`
	Construction bool        `json:"construction"`
	StartAt      *geom.Vec2  `json:"start_at"`
	EndAt        *geom.Vec2  `json:"end_at"`
	CenterAt     *geom.Vec2  `json:"center_at"`
	ApexAt       *geom.Vec2  `json:"apex_at"`
	Radius       *float64    `json:"radius"`
	PointsAt     []geom.Vec2 `json:"points_at"`
}

// checkSketch compares every solved curve of the built sketch with the curve Fusion recorded.
func (r *Runner) checkSketch(ctx context.Context, s timeline.Step, st *state) ([]gate.Diff, error) {
	rec, err := s.Sketch()
	if err != nil {
		return nil, err
	}
	reply, err := r.eng.Apply(ctx, sc.Command{ID: "sketch.inspect", Params: map[string]any{"sketch": rec.Name}})
	if err != nil {
		return nil, err
	}
	var doc struct {
		Curves []solvedCurve `json:"curves"`
	}
	if err := json.Unmarshal(reply.Raw, &doc); err != nil {
		return nil, fmt.Errorf("decode sketch.inspect: %w", err)
	}
	byID := map[string]solvedCurve{}
	for _, c := range doc.Curves {
		byID[c.ID] = c
	}
	var diffs []gate.Diff
	ids := st.curveIDs
	if ids == nil {
		ids = translate.CurveIDs(rec)
	}
	for i, id := range ids {
		if id == "" {
			continue
		}
		built, ok := byID[id]
		if !ok {
			diffs = append(diffs, gate.Diff{Body: rec.Name, Field: "sketch curve " + id, Note: "recorded curve is missing in SolidCraft"})
			continue
		}
		diffs = append(diffs, compareCurve(rec.Name, id, rec.Curves[i], built)...)
	}
	return diffs, nil
}

func compareCurve(sketch, id string, c timeline.Curve, built solvedCurve) []gate.Diff {
	var diffs []gate.Diff
	point := func(role string, want *geom.Vec2, got *geom.Vec2) {
		if want == nil {
			return
		}
		if got == nil {
			diffs = append(diffs, gate.Diff{Body: sketch, Field: fmt.Sprintf("sketch curve %s %s", id, role), Note: "SolidCraft does not report this point"})
			return
		}
		if d := math.Hypot(want[0]-got[0], want[1]-got[1]); d > sketchTolerance {
			diffs = append(diffs, gate.Diff{Body: sketch, Field: fmt.Sprintf("sketch curve %s %s", id, role), Recorded: 0, Built: d, Limit: sketchTolerance, Note: fmt.Sprintf("recorded %v, built %v", *want, *got)})
		}
	}
	if built.Construction != c.Construction {
		diffs = append(diffs, gate.Diff{Body: sketch, Field: "sketch curve " + id + " construction", Note: fmt.Sprintf("recorded %v, built %v", c.Construction, built.Construction)})
	}
	switch c.Type {
	case "line":
		start, end := built.StartAt, built.EndAt
		if near(c.Start, end) && near(c.End, start) {
			start, end = end, start
		}
		point("start", c.Start, start)
		point("end", c.End, end)
	case "circle", "arc":
		point("center", c.Center, built.CenterAt)
		if c.Type == "arc" {
			point("start", c.Start, built.StartAt)
			point("end", c.End, built.EndAt)
		}
		if built.Radius == nil || math.Abs(*built.Radius-c.Radius) > sketchTolerance {
			diffs = append(diffs, gate.Diff{Body: sketch, Field: "sketch curve " + id + " radius", Recorded: c.Radius, Limit: sketchTolerance})
		}
	case "conic":
		n := c.Nurbs
		if n != nil && len(n.ControlPoints) == 3 {
			p := n.ControlPoints
			start, apex, end := geom.Vec2{p[0][0], p[0][1]}, geom.Vec2{p[1][0], p[1][1]}, geom.Vec2{p[2][0], p[2][1]}
			point("start", &start, built.StartAt)
			point("apex", &apex, built.ApexAt)
			point("end", &end, built.EndAt)
		}
	default:
		n := c.Nurbs
		if n == nil {
			return diffs
		}
		if len(built.PointsAt) != len(n.ControlPoints) {
			return append(diffs, gate.Diff{Body: sketch, Field: "sketch curve " + id + " control points", Recorded: float64(len(n.ControlPoints)), Built: float64(len(built.PointsAt))})
		}
		for k, p := range n.ControlPoints {
			want := geom.Vec2{p[0], p[1]}
			got := built.PointsAt[k]
			point(fmt.Sprintf("control point %d", k), &want, &got)
		}
	}
	return diffs
}

// sketchSummary says how far SolidCraft's solver leaves the built sketch compared with Fusion's own state.
func (r *Runner) sketchSummary(ctx context.Context, s timeline.Step) string {
	rec, err := s.Sketch()
	if err != nil {
		return ""
	}
	reply, err := r.eng.Apply(ctx, sc.Command{ID: "sketch.solve", Params: map[string]any{"sketch": rec.Name}})
	if err != nil {
		return ""
	}
	var solved struct {
		DOF    int    `json:"dof"`
		Status string `json:"status"`
	}
	if json.Unmarshal(reply.Raw, &solved) != nil {
		return ""
	}
	fusion := "not fully constrained"
	if rec.FullyConstrained {
		fusion = "fully constrained"
	}
	return fmt.Sprintf("; %s, %d degrees of freedom (Fusion: %s)", solved.Status, solved.DOF, fusion)
}

// sketchAfterStop builds a sketch that comes after the step where the run stopped. A sketch holds only its own curves,
// so it needs no body from the steps that were not built; the gate is the curve check alone.
func (r *Runner) sketchAfterStop(ctx context.Context, s timeline.Step, st *state) (report.StepRecord, []sc.Command) {
	rec := report.StepRecord{Index: s.Index, Name: s.Name, Entity: s.Entity, Verdict: report.NotReached}
	if s.Suppressed {
		rec.Verdict = report.SkippedSuppressed
		return rec, nil
	}
	tr, err := r.reg.Lookup(s)
	if err != nil {
		return rec, nil
	}
	plan, err := tr.Translate(ctx, newWorld(r.eng, st), s)
	if err != nil {
		rec.Error = err.Error()
		return rec, nil
	}
	cands, err := r.freeSketchNames(ctx, plan.Candidates)
	if err != nil {
		rec.Error = err.Error()
		return rec, nil
	}
	for _, cand := range cands {
		checkpoint, err := r.eng.Checkpoint(ctx)
		if err != nil {
			return rec, nil
		}
		if err := r.applyCandidate(ctx, st, cand, map[string]bool{}); err == nil {
			diffs, checkErr := r.checkSketch(ctx, s, st)
			if checkErr == nil && len(diffs) == 0 {
				_ = r.eng.Forget(ctx, checkpoint)
				rec.Verdict = report.SketchOnly
				rec.Construction = "built after the stop, curves checked, no body gate: " + cand.Label
				if st.planNote != "" {
					rec.Construction += ": " + st.planNote
				}
				rec.Construction += r.sketchSummary(ctx, s)
				if len(st.refused) > 0 {
					rec.Construction += "; refused by SolidCraft and left out: " + strings.Join(st.refused, "; ")
				}
				return rec, st.applied
			}
		}
		_ = r.eng.Restore(ctx, checkpoint, true)
	}
	return rec, nil
}
