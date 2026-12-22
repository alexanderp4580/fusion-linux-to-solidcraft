package runner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"

	"fusionexport/converter/internal/gate"
	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/identity"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
	"fusionexport/converter/internal/translate"
)

// try applies one candidate and measures it. It returns the gate differences; none means the step is exact.
func (r *Runner) try(ctx context.Context, s timeline.Step, st *state, cand translate.Candidate) ([]gate.Diff, map[string]sc.Measurement, error) {
	st.note = nil
	st.applied, st.refused = nil, nil
	touched := map[string]bool{}
	if cand.Lift {
		built, err := r.lift(ctx, s, cand.Commands[0], touched)
		if err != nil {
			return nil, nil, err
		}
		st.lifted = built
		return r.judge(ctx, s, st, touched)
	}
	if err := r.applyCandidate(ctx, st, cand, touched); err != nil {
		return nil, nil, err
	}
	diffs, built, err := r.judge(ctx, s, st, touched)
	if err != nil || s.Entity != "Sketch" {
		return diffs, built, err
	}
	sketchDiffs, err := r.checkSketch(ctx, s, st)
	return append(diffs, sketchDiffs...), built, err
}

// judge measures what the candidate built and compares it with the record: strict first, then the functional limits.
func (r *Runner) judge(ctx context.Context, s timeline.Step, st *state, touched map[string]bool) ([]gate.Diff, map[string]sc.Measurement, error) {
	strict, built, err := r.compare(ctx, s, st, touched, r.tolerance(st), gate.StrictFaces())
	if err != nil || len(strict) == 0 {
		return strict, built, err
	}
	loose, faceLoose := gate.Functional()
	loose = gate.Inherit(loose, st.inherited)
	left, built, err := r.compare(ctx, s, st, touched, loose, faceLoose)
	if err != nil || len(left) > 0 {
		return left, built, err
	}
	st.note = &difference{diffs: strict}
	return nil, built, nil
}

func (r *Runner) compare(ctx context.Context, s timeline.Step, st *state, touched map[string]bool, tol gate.Tolerances, faceArea geom.AreaLimit) ([]gate.Diff, map[string]sc.Measurement, error) {
	var diffs []gate.Diff
	names, err := r.eng.BodyNames(ctx)
	if err != nil {
		return nil, nil, err
	}
	diffs = append(diffs, bodySet(s.BodiesAfter, names)...)
	created, changed := timeline.Delta(st.recorded, s.BodiesAfter)
	for _, n := range created {
		touched[n] = true
	}
	for _, n := range changed {
		touched[n] = true
	}
	measureNames := make([]string, 0, len(touched))
	for n := range touched {
		if slices.Contains(names, n) {
			measureNames = append(measureNames, n)
		}
	}
	slices.Sort(measureNames)
	measured, err := r.eng.Measure(ctx, measureNames)
	if err != nil {
		return nil, nil, err
	}
	built := make(map[string]sc.Measurement, len(st.built)+len(measured))
	for n, m := range st.built {
		built[n] = m
	}
	fresh := map[string]sc.Measurement{}
	for _, m := range measured {
		built[m.Name] = m
		fresh[m.Name] = m
	}
	r.logMargins(s, built)
	diffs = append(diffs, gate.Bodies(tol, s.BodiesAfter, built)...)
	diffs = append(diffs, gate.Totals(tol, s.State, visible(s.BodiesAfter, built))...)
	faceDiffs, err := r.checkFaces(ctx, s, faceArea, tol.Box)
	if err != nil {
		return nil, nil, err
	}
	return append(diffs, faceDiffs...), fresh, nil
}

func bodySet(recorded []timeline.Body, built []string) []gate.Diff {
	var diffs []gate.Diff
	want := map[string]bool{}
	for _, b := range recorded {
		if !b.Solid {
			continue
		}
		want[b.Name] = true
		if !slices.Contains(built, b.Name) {
			diffs = append(diffs, gate.Diff{Body: b.Name, Field: "body set", Note: "recorded body is missing in SolidCraft"})
		}
	}
	for _, n := range built {
		if !want[n] {
			diffs = append(diffs, gate.Diff{Body: n, Field: "body set", Note: "SolidCraft has a body Fusion does not record"})
		}
	}
	return diffs
}

func visible(recorded []timeline.Body, built map[string]sc.Measurement) []sc.Measurement {
	var out []sc.Measurement
	for _, b := range recorded {
		if b.Solid && b.Visible {
			if m, ok := built[b.Name]; ok {
				out = append(out, m)
			}
		}
	}
	return out
}

// checkFaces matches every recorded face of the step to one built face, one to one.
func (r *Runner) checkFaces(ctx context.Context, s timeline.Step, area geom.AreaLimit, position float64) ([]gate.Diff, error) {
	byBody := map[string][]timeline.FaceRecord{}
	for _, f := range s.Faces {
		byBody[f.Body] = append(byBody[f.Body], f)
	}
	var diffs []gate.Diff
	for _, body := range sortedKeys(byBody) {
		built, err := r.eng.Faces(ctx, body)
		if err != nil {
			return nil, fmt.Errorf("faces of %s after step %d: %w", body, s.Index, err)
		}
		if _, err := identity.MatchFacesWithin(byBody[body], built, area, position); err != nil {
			diffs = append(diffs, gate.Diff{Body: body, Field: "faces", Note: err.Error()})
		}
	}
	return diffs, nil
}

func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func (r *Runner) logMargins(s timeline.Step, built map[string]sc.Measurement) {
	if !r.log.Enabled(context.Background(), slog.LevelDebug) {
		return
	}
	for _, rec := range s.BodiesAfter {
		if m, ok := built[rec.Name]; ok && rec.Solid {
			g := gate.MarginsOf(rec, m)
			r.log.Debug("gate.margins", "step", s.Index, "body", rec.Name, "volume", g.Volume, "area", g.Area, "center", g.Center, "box", g.Box)
		}
	}
}

// applyWithRetry applies a command. When SolidCraft refuses it, the command's Retry patches are tried in order.
// It returns the command that worked, so the kept script replays the same way.
func (r *Runner) applyWithRetry(ctx context.Context, c sc.Command) (sc.Reply, sc.Command, error) {
	reply, err := r.eng.Apply(ctx, c)
	if err == nil || len(c.Retry) == 0 {
		return reply, c, err
	}
	var refused *sc.CommandError
	if !errors.As(err, &refused) {
		return reply, c, err
	}
	for _, patch := range c.Retry {
		params := make(map[string]any, len(c.Params)+len(patch))
		for k, v := range c.Params {
			params[k] = v
		}
		for k, v := range patch {
			params[k] = v
		}
		again := sc.Command{ID: c.ID, Params: params}
		if reply, retryErr := r.eng.Apply(ctx, again); retryErr == nil {
			return reply, again, nil
		}
	}
	return reply, c, err
}

// refusal names an optional command SolidCraft refused and why, in one short line.
func refusal(c sc.Command, err error) string {
	var refused *sc.CommandError
	message := err.Error()
	if errors.As(err, &refused) {
		message = refused.Message
	}
	if i := strings.Index(message, "\n"); i >= 0 {
		message = message[:i]
	}
	if len(message) > 120 {
		message = message[:120]
	}
	return fmt.Sprintf("%s %v: %s", c.ID, c.Params, message)
}

// applyAll applies the candidate's commands. An optional command SolidCraft refuses is skipped and listed in st.refused.
func (r *Runner) applyAll(ctx context.Context, st *state, cand translate.Candidate, touched map[string]bool) error {
	st.applied, st.refused = nil, nil
	for _, c := range cand.Commands {
		if c.ID == "sketch.finish" && cand.LockSketch != "" {
			if err := r.lockLoose(ctx, st, cand.LockSketch); err != nil {
				return err
			}
		}
		reply, kept, err := r.applyWithRetry(ctx, c)
		if err != nil {
			if !c.Optional {
				return err
			}
			st.refused = append(st.refused, refusal(c, err))
			continue
		}
		st.noteWeakened(c, kept)
		st.applied = append(st.applied, kept)
		for _, name := range reply.Touched() {
			touched[name] = true
		}
	}
	return nil
}

// applyCandidate applies a candidate: a phased sketch plan, or its plain command list.
func (r *Runner) applyCandidate(ctx context.Context, st *state, cand translate.Candidate, touched map[string]bool) error {
	st.curveIDs, st.planNote, st.drawn, st.gaps = nil, "", nil, nil
	if cand.Sketch != nil {
		return r.runSketchPlan(ctx, st, cand.Sketch)
	}
	return r.applyAll(ctx, st, cand, touched)
}
