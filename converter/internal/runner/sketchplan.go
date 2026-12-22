package runner

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
	"fusionexport/converter/internal/translate"
)

// solved is one curve as SolidCraft's sketch.inspect reports it, with the ids of its points.
type solved struct {
	ID           string      `json:"id"`
	Type         string      `json:"type"`
	Construction bool        `json:"construction"`
	Start        string      `json:"start"`
	End          string      `json:"end"`
	Center       string      `json:"center"`
	Apex         string      `json:"apex"`
	StartAt      *geom.Vec2  `json:"start_at"`
	EndAt        *geom.Vec2  `json:"end_at"`
	CenterAt     *geom.Vec2  `json:"center_at"`
	ApexAt       *geom.Vec2  `json:"apex_at"`
	Radius       *float64    `json:"radius"`
	Points       []string    `json:"points"`
	PointsAt     []geom.Vec2 `json:"points_at"`
}

func (r *Runner) inspectSketch(ctx context.Context, name string) ([]solved, error) {
	reply, err := r.eng.Apply(ctx, sc.Command{ID: "sketch.inspect", Params: map[string]any{"sketch": name}})
	if err != nil {
		return nil, err
	}
	var doc struct {
		Curves []solved `json:"curves"`
	}
	if err := json.Unmarshal(reply.Raw, &doc); err != nil {
		return nil, fmt.Errorf("decode sketch.inspect: %w", err)
	}
	return doc.Curves, nil
}

func near(a, b *geom.Vec2) bool {
	return a != nil && b != nil && math.Hypot(a[0]-b[0], a[1]-b[1]) <= sketchTolerance
}

func nearV(a geom.Vec2, b *geom.Vec2) bool { return near(&a, b) }

// sameCurve says whether SolidCraft's curve is the recorded one, whichever way round its ends run.
func sameCurve(c timeline.Curve, b solved) bool {
	switch c.Type {
	case "line":
		return b.Type == "line" && ((near(c.Start, b.StartAt) && near(c.End, b.EndAt)) || (near(c.Start, b.EndAt) && near(c.End, b.StartAt)))
	case "circle":
		return b.Type == "circle" && near(c.Center, b.CenterAt) && b.Radius != nil && math.Abs(*b.Radius-c.Radius) <= sketchTolerance
	case "arc":
		return b.Type == "arc" && near(c.Center, b.CenterAt) && b.Radius != nil && math.Abs(*b.Radius-c.Radius) <= sketchTolerance &&
			((near(c.Start, b.StartAt) && near(c.End, b.EndAt)) || (near(c.Start, b.EndAt) && near(c.End, b.StartAt)))
	case "conic":
		n := c.Nurbs
		if b.Type != "conic" || n == nil || len(n.ControlPoints) != 3 {
			return false
		}
		s, a, e := geom.Vec2{n.ControlPoints[0][0], n.ControlPoints[0][1]}, geom.Vec2{n.ControlPoints[1][0], n.ControlPoints[1][1]}, geom.Vec2{n.ControlPoints[2][0], n.ControlPoints[2][1]}
		return nearV(a, b.ApexAt) && ((nearV(s, b.StartAt) && nearV(e, b.EndAt)) || (nearV(s, b.EndAt) && nearV(e, b.StartAt)))
	}
	n := c.Nurbs
	if n == nil || b.Type != "spline" || len(b.PointsAt) != len(n.ControlPoints) {
		return false
	}
	return splineMatches(n, b.PointsAt, false) || splineMatches(n, b.PointsAt, true)
}

func splineMatches(n *timeline.Nurbs, got []geom.Vec2, reversed bool) bool {
	for k, p := range n.ControlPoints {
		g := got[k]
		if reversed {
			g = got[len(got)-1-k]
		}
		if math.Hypot(p[0]-g[0], p[1]-g[1]) > sketchTolerance {
			return false
		}
	}
	return true
}

// pointIDs ties the recorded point tokens of a matched curve to SolidCraft's point ids, by where the points lie.
func pointIDs(c timeline.Curve, b solved) map[string]string {
	out := map[string]string{}
	set := func(role string, at *geom.Vec2, id string, builtAt *geom.Vec2) {
		if token := c.PointTokens[role]; token != "" && id != "" && near(at, builtAt) {
			out[token] = id
		}
	}
	switch c.Type {
	case "line", "arc":
		set("start", c.Start, b.Start, b.StartAt)
		set("start", c.Start, b.End, b.EndAt)
		set("end", c.End, b.End, b.EndAt)
		set("end", c.End, b.Start, b.StartAt)
		if c.Type == "arc" {
			set("center", c.Center, b.Center, b.CenterAt)
		}
	case "circle":
		set("center", c.Center, b.Center, b.CenterAt)
	default:
		n := c.Nurbs
		if n == nil || len(b.Points) == 0 {
			return out
		}
		if c.Type == "conic" {
			return out
		}
		reversed := !splineMatches(n, b.PointsAt, false)
		at := func(k int) int {
			if reversed {
				return len(b.Points) - 1 - k
			}
			return k
		}
		for k, token := range c.PointTokenList {
			if k < len(b.Points) {
				out[token] = b.Points[at(k)]
			}
		}
		if t := c.PointTokens["start"]; t != "" {
			out[t] = b.Points[at(0)]
		}
		if t := c.PointTokens["end"]; t != "" {
			out[t] = b.Points[at(len(b.Points)-1)]
		}
	}
	return out
}

func curveByToken(rec timeline.SketchRecord, token string) (timeline.Curve, int, bool) {
	for i, c := range rec.Curves {
		if c.Token == token {
			return c, i, true
		}
	}
	return timeline.Curve{}, 0, false
}

// runSketchPlan builds a phased sketch: plain curves, then each generator checked against the recorded curves, then the relations.
func (r *Runner) runSketchPlan(ctx context.Context, st *state, plan *translate.SketchPlan) error {
	st.applied, st.refused, st.planNote = nil, nil, ""
	rec := plan.Rec
	apply := func(c sc.Command) error {
		_, kept, err := r.applyWithRetry(ctx, c)
		if err != nil {
			if !c.Optional {
				return err
			}
			st.refused = append(st.refused, refusal(c, err))
			return nil
		}
		st.noteWeakened(c, kept)
		st.applied = append(st.applied, kept)
		return nil
	}
	for _, c := range plan.Before {
		if err := apply(c); err != nil {
			return err
		}
	}
	if err := apply(plan.Create); err != nil {
		return err
	}
	for _, c := range plan.Plain {
		if err := apply(c); err != nil {
			return err
		}
	}
	curves, points := map[string]string{}, map[string]string{}
	for k, v := range plan.Curves {
		curves[k] = v
	}
	for k, v := range plan.Points {
		points[k] = v
	}
	now, err := r.inspectSketch(ctx, rec.Name)
	if err != nil {
		return err
	}
	byID := map[string]solved{}
	known := map[string]bool{}
	for _, b := range now {
		byID[b.ID] = b
		known[b.ID] = true
	}
	for _, m := range plan.PlainSplines {
		for t, id := range pointIDs(m.Curve, byID[m.ID]) {
			points[t] = id
		}
	}
	pending := plan.Generators
	for len(pending) > 0 {
		var waiting []translate.Generator
		for _, g := range pending {
			if !hasAll(curves, points, g.Needs) {
				waiting = append(waiting, g)
				continue
			}
			if err := r.runOrDraw(ctx, st, rec, g, curves, points, known); err != nil {
				return err
			}
		}
		if len(waiting) == len(pending) {
			return fmt.Errorf("%s waits for curves that are never made", waiting[0].Name)
		}
		pending = waiting
	}
	now, err = r.inspectSketch(ctx, rec.Name)
	if err != nil {
		return err
	}
	pointAt := map[string]geom.Vec2{}
	for _, b := range now {
		for k, id := range b.Points {
			if k < len(b.PointsAt) {
				pointAt[id] = b.PointsAt[k]
			}
		}
		for id, at := range map[string]*geom.Vec2{b.Start: b.StartAt, b.End: b.EndAt, b.Center: b.CenterAt, b.Apex: b.ApexAt} {
			if id != "" && at != nil {
				pointAt[id] = *at
			}
		}
	}
	cmds, made, skipped := plan.Relations(curves, points, pointAt)
	st.planNote = made + skipped
	if gap := strings.TrimPrefix(skipped, "; "); gap != "" {
		st.gaps = append(st.gaps, gap)
	}
	for _, note := range st.drawn {
		st.addNote(note)
	}
	for _, c := range cmds {
		if err := apply(c); err != nil {
			return err
		}
	}
	if rec.FullyConstrained {
		if err := r.lockLoose(ctx, st, rec.Name); err != nil {
			return err
		}
	}
	if err := apply(sc.Command{ID: "sketch.finish", Params: map[string]any{}}); err != nil {
		return err
	}
	st.curveIDs = make([]string, len(rec.Curves))
	for i, c := range rec.Curves {
		st.curveIDs[i] = curves[c.Token]
	}
	return nil
}

func hasAll(curves, points map[string]string, tokens []string) bool {
	for _, t := range tokens {
		if _, ok := curves[t]; ok {
			continue
		}
		if _, ok := points[t]; !ok {
			return false
		}
	}
	return true
}

// runGenerator tries each variant of a generator command and keeps the first whose new curves are exactly the recorded ones.
func (r *Runner) runGenerator(ctx context.Context, st *state, rec timeline.SketchRecord, g translate.Generator, curves, points map[string]string, known map[string]bool) error {
	var reasons []string
	for _, variant := range g.Variants(curves) {
		checkpoint, err := r.eng.Checkpoint(ctx)
		if err != nil {
			return err
		}
		reason := func() string {
			_, kept, err := r.applyWithRetry(ctx, variant)
			if err != nil {
				return refusal(variant, err)
			}
			now, err := r.inspectSketch(ctx, rec.Name)
			if err != nil {
				return err.Error()
			}
			var fresh []solved
			for _, b := range now {
				if !known[b.ID] {
					fresh = append(fresh, b)
				}
			}
			if len(fresh) != len(g.Makes) {
				return fmt.Sprintf("%s made %d curves, Fusion recorded %d", variant.ID, len(fresh), len(g.Makes))
			}
			claimed := map[string]bool{}
			wrongFlag := map[bool][]string{}
			gotCurves, gotPoints := map[string]string{}, map[string]string{}
			for _, token := range g.Makes {
				c, _, ok := curveByToken(rec, token)
				if !ok {
					return "recorded curve " + token + " is missing"
				}
				match := -1
				for k, b := range fresh {
					if !claimed[b.ID] && sameCurve(c, b) {
						match = k
						break
					}
				}
				if match < 0 {
					return fmt.Sprintf("%s made curves that differ from the recorded %s", variant.ID, c.Type)
				}
				claimed[fresh[match].ID] = true
				gotCurves[token] = fresh[match].ID
				if fresh[match].Construction != c.Construction {
					wrongFlag[c.Construction] = append(wrongFlag[c.Construction], fresh[match].ID)
				}
				for t, id := range pointIDs(c, fresh[match]) {
					gotPoints[t] = id
				}
			}
			for t, id := range gotCurves {
				curves[t] = id
			}
			for t, id := range gotPoints {
				points[t] = id
			}
			for _, b := range fresh {
				known[b.ID] = true
			}
			fixes, err := r.setConstruction(ctx, wrongFlag)
			if err != nil {
				return err.Error()
			}
			st.applied = append(append(st.applied, kept), fixes...)
			return ""
		}()
		if reason == "" {
			_ = r.eng.Forget(ctx, checkpoint)
			return nil
		}
		reasons = append(reasons, reason)
		if err := r.eng.Restore(ctx, checkpoint, false); err != nil {
			return err
		}
	}
	return fmt.Errorf("%s did not reproduce Fusion's curves: %s", g.Name, strings.Join(reasons, " | "))
}

// setConstruction gives generated curves Fusion's flag: SolidCraft's generators do not copy it, and a construction line left normal splits the profiles.
func (r *Runner) setConstruction(ctx context.Context, byValue map[bool][]string) ([]sc.Command, error) {
	var applied []sc.Command
	for _, value := range []bool{true, false} {
		if len(byValue[value]) == 0 {
			continue
		}
		_, kept, err := r.applyWithRetry(ctx, sc.Command{ID: "sketch.construction", Params: map[string]any{"curves": byValue[value], "value": value}})
		if err != nil {
			return nil, err
		}
		applied = append(applied, kept)
	}
	return applied, nil
}
