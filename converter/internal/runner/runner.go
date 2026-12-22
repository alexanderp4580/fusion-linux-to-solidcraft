package runner

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"fusionexport/converter/internal/gate"
	"fusionexport/converter/internal/report"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
	"fusionexport/converter/internal/translate"
)

var ErrStepFailed = errors.New("a step is not exact")

type Options struct {
	StopAfter int
	Tolerance gate.Tolerances
	Frozen    FrozenSource
	KeepGoing bool
}

// FrozenSource supplies Fusion's own geometry for steps SolidCraft cannot build, and the reference measurements that follow them.
type FrozenSource interface {
	Delta(step int) (translate.Frozen, bool)
	Override(step timeline.Step) (timeline.Step, bool)
}

type Runner struct {
	eng  Engine
	reg  *translate.Registry
	log  *slog.Logger
	opts Options
}

func New(eng Engine, reg *translate.Registry, log *slog.Logger, opts Options) *Runner {
	return &Runner{eng: eng, reg: reg, log: log, opts: opts}
}

// state is what the runner knows after the last exact step.
type state struct {
	sketches map[string]timeline.SketchRecord
	recorded []timeline.Body
	built    map[string]sc.Measurement
	frozen   bool
	note     *difference
	// lifted holds the commands the last lift candidate applied.
	lifted []sc.Command
	// inherited holds the diffs of earlier steps that passed only the functional limits.
	inherited []gate.Diff
	// applied holds the commands the last candidate kept; refused lists the optional commands SolidCraft refused.
	applied []sc.Command
	refused []string
	// curveIDs holds the SolidCraft id of each recorded curve of a phased sketch; planNote and drawn describe how the sketch was built.
	curveIDs []string
	planNote string
	gaps     []string
	drawn    []string
	// sketchCurveIDs keeps curveIDs of each accepted sketch for later steps that name a curve.
	sketchCurveIDs map[string][]string
}

// Run builds the design. It returns the report and the script of every command that was kept.
// The error is ErrStepFailed or a wrapped ErrUnsupported when the run stopped early.
func (r *Runner) Run(ctx context.Context, d timeline.Design) (report.Report, []sc.Command, error) {
	started := time.Now()
	rep := report.Report{Design: d.Name, Schema: d.Schema}
	r.log.Info("design.start", "design", d.Name, "steps", len(d.Steps), "marker", d.MarkerPosition)
	finish := func(result report.Verdict, err error) (report.Report, []sc.Command, error) {
		rep.Result = result
		rep.Milliseconds = time.Since(started).Milliseconds()
		r.log.Info("design.done", "design", d.Name, "verdict", result, "exact", rep.Count(report.Exact), "duration_ms", rep.Milliseconds)
		return rep, nil, err
	}
	rep.Unsupported = r.precheck(d)
	for _, u := range rep.Unsupported {
		r.log.Warn("precheck.unsupported", "design", d.Name, "step", u.Index, "name", u.Name, "entity", u.Entity, "reason", u.Reason)
	}
	script, err := r.addParameters(ctx, d)
	if err != nil {
		return finish(report.Failed, err)
	}
	st := &state{built: map[string]sc.Measurement{}, sketches: sketchRecords(d)}
	rollbackAt := -1
	withRollback := func(script []sc.Command) []sc.Command {
		if rollbackAt < 0 {
			return script
		}
		return append(script, sc.Command{ID: "timeline.rollback", Params: map[string]any{"position": rollbackAt}})
	}
	var unmatched error
	for _, s := range d.Steps {
		if !d.Active(s) && rollbackAt < 0 {
			listed, err := r.featureList(ctx)
			if err != nil {
				return finish(report.Failed, err)
			}
			rollbackAt = len(listed)
		}
		rec, cmds, err := r.step(ctx, d, s, st)
		rep.Steps = append(rep.Steps, rec)
		script = append(script, cmds...)
		if err != nil && r.opts.KeepGoing && ctx.Err() == nil {
			unmatched = err
		} else if err != nil {
			index := s.Index
			rep.StoppedAt = &index
			for _, rest := range d.Steps[s.Index+1:] {
				if rest.Entity != "Sketch" {
					rep.Steps = append(rep.Steps, report.StepRecord{Index: rest.Index, Name: rest.Name, Entity: rest.Entity, Verdict: report.NotReached})
					continue
				}
				later, laterCmds := r.sketchAfterStop(ctx, rest, st)
				rep.Steps = append(rep.Steps, later)
				script = append(script, laterCmds...)
			}
			rep.Result = rec.Verdict
			rep.Milliseconds = time.Since(started).Milliseconds()
			r.log.Error("design.done", "design", d.Name, "verdict", rec.Verdict, "stopped_at", s.Index, "exact", rep.Count(report.Exact), "duration_ms", rep.Milliseconds, "error", err)
			return rep, withRollback(script), err
		}
		if r.opts.StopAfter >= 0 && s.Index >= r.opts.StopAfter {
			break
		}
	}
	if n := rep.Count(report.Forced); unmatched == nil && n > 0 {
		unmatched = fmt.Errorf("%w: %d steps were applied without matching Fusion", ErrStepFailed, n)
	}
	if unmatched != nil {
		rep.Result = report.Failed
		rep.Milliseconds = time.Since(started).Milliseconds()
		r.log.Error("design.done", "design", d.Name, "verdict", rep.Result, "exact", rep.Count(report.Exact), "forced", rep.Count(report.Forced), "duration_ms", rep.Milliseconds, "error", unmatched)
		return rep, withRollback(script), unmatched
	}
	rep.Result = resultOf(rep)
	if rep.Result != report.Exact {
		r.log.Warn("design.not_exact", "design", d.Name, "verdict", rep.Result, "incomplete", rep.Count(report.Incomplete), "differs", rep.Count(report.Differs), "frozen", rep.Count(report.Frozen), "deferred", rep.Count(report.Deferred))
	}
	rep.Milliseconds = time.Since(started).Milliseconds()
	r.log.Info("design.done", "design", d.Name, "verdict", rep.Result, "exact", rep.Count(report.Exact), "deferred", rep.Count(report.Deferred), "duration_ms", rep.Milliseconds)
	return rep, withRollback(script), nil
}

func (r *Runner) precheck(d timeline.Design) []report.UnsupportedRecord {
	var bad []report.UnsupportedRecord
	for _, s := range d.Steps {
		if s.Suppressed || (r.opts.StopAfter >= 0 && s.Index > r.opts.StopAfter) {
			continue
		}
		if _, err := r.reg.Lookup(s); err != nil {
			var u *translate.Unsupported
			reason := err.Error()
			if errors.As(err, &u) {
				reason = u.Reason
			}
			bad = append(bad, report.UnsupportedRecord{Index: s.Index, Name: s.Name, Entity: s.Entity, Reason: reason})
		}
	}
	return bad
}

func (r *Runner) addParameters(ctx context.Context, d timeline.Design) ([]sc.Command, error) {
	cmds := make([]sc.Command, 0, len(d.Parameters))
	for _, p := range d.Parameters {
		c := sc.Command{ID: "parameters.add", Params: map[string]any{"name": p.Name, "expression": p.Expression, "unit": p.Unit}}
		if _, err := r.eng.Apply(ctx, c); err != nil {
			return nil, fmt.Errorf("parameter %s = %q: %w", p.Name, p.Expression, err)
		}
		cmds = append(cmds, c)
	}
	return cmds, nil
}

func (r *Runner) step(ctx context.Context, d timeline.Design, s timeline.Step, st *state) (report.StepRecord, []sc.Command, error) {
	started := time.Now()
	rec := report.StepRecord{Index: s.Index, Name: s.Name, Entity: s.Entity}
	switch {
	case s.Suppressed:
		rec.Verdict = report.SkippedSuppressed
		return rec, nil, nil
	}
	r.log.Debug("step.start", "design", d.Name, "step", s.Index, "name", s.Name, "entity", s.Entity)
	cmds, err := r.build(ctx, s, st, &rec)
	rec.Milliseconds = time.Since(started).Milliseconds()
	if err != nil {
		rec.Verdict = report.Failed
		if errors.Is(err, translate.ErrUnsupported) {
			rec.Verdict = report.Unsupported
		}
		rec.Error = err.Error()
		return rec, nil, fmt.Errorf("%w: %w", ErrStepFailed, err)
	}
	rec.Verdict = report.Exact
	switch {
	case rec.Forced:
		rec.Verdict = report.Forced
	case rec.Note != nil && rec.Note.Kind == string(report.Differs):
		rec.Verdict = report.Differs
	case rec.Frozen:
		rec.Verdict = report.Frozen
	case rec.Deferred != "":
		rec.Verdict = report.Deferred
	}
	if len(rec.Missing) > 0 && !rec.Forced {
		rec.Verdict = report.Incomplete
	}
	rec.Commands = cmds
	if !d.Active(s) {
		rec.Construction = "rolled back in Fusion, built here; the marker is rolled back at the end: " + rec.Construction
	}
	r.log.Info("step.done", "design", d.Name, "step", s.Index, "name", s.Name, "entity", s.Entity, "verdict", rec.Verdict, "candidate", rec.Construction, "duration_ms", rec.Milliseconds)
	return rec, cmds, nil
}

func (r *Runner) build(ctx context.Context, s timeline.Step, st *state, rec *report.StepRecord) ([]sc.Command, error) {
	tr, err := r.reg.Lookup(s)
	if err != nil {
		return nil, err
	}
	checkpoint, err := r.eng.Checkpoint(ctx)
	if err != nil {
		return nil, fmt.Errorf("checkpoint before step %d: %w", s.Index, err)
	}
	over, haveOver := r.override(s)
	// After a frozen step st.recorded holds the reference values, so the step is read with the same ones.
	read := s
	if st.frozen && haveOver {
		read = over
	}
	plan, err := tr.Translate(ctx, newWorld(r.eng, st), read)
	if err != nil {
		return nil, err
	}
	if plan.Deferred != "" {
		rec.Deferred = plan.Deferred
		plan.Candidates = []translate.Candidate{{Label: "deferred: " + plan.Deferred}}
	}
	if st.frozen && !haveOver {
		return nil, fmt.Errorf("step %d %s (%s): follows a frozen step and has no reference measurement of Fusion's exported state", s.Index, s.Name, s.Entity)
	}
	if cand, ok := r.frozenCandidate(read, st, haveOver); ok {
		plan.Candidates = append(plan.Candidates, cand)
	}
	if plan.Candidates, err = r.freeSketchNames(ctx, plan.Candidates); err != nil {
		return nil, err
	}
	for _, cand := range plan.Candidates {
		gated := s
		if cand.Frozen || st.frozen {
			gated = over
		}
		diffs, built, err := r.try(ctx, gated, st, cand)
		if err == nil && len(diffs) == 0 {
			return r.accept(ctx, checkpoint, s, gated, st, cand, built, rec)
		}
		entry := report.CandidateRecord{Label: cand.Label, Diffs: diffs}
		if err != nil {
			entry.Error = err.Error()
		}
		rec.Candidates = append(rec.Candidates, entry)
		r.log.Info("candidate.rejected", "step", s.Index, "name", s.Name, "candidate", cand.Label, "error", entry.Error, "diffs", len(diffs))
		if restoreErr := r.eng.Restore(ctx, checkpoint, true); restoreErr != nil {
			return nil, fmt.Errorf("restore after rejected candidate of step %d: %w", s.Index, restoreErr)
		}
	}
	if r.opts.KeepGoing {
		return r.force(ctx, checkpoint, s, st, plan.Candidates, rec)
	}
	return nil, r.failure(s, rec)
}

// force keeps the candidate that SolidCraft ran with the fewest differences, so later steps can still be tried.
func (r *Runner) force(ctx context.Context, checkpoint int, s timeline.Step, st *state, cands []translate.Candidate, rec *report.StepRecord) ([]sc.Command, error) {
	best := -1
	for i, entry := range rec.Candidates {
		if entry.Error == "" && !cands[i].Frozen && (best < 0 || len(entry.Diffs) < len(rec.Candidates[best].Diffs)) {
			best = i
		}
	}
	if best >= 0 {
		_, built, err := r.try(ctx, s, st, cands[best])
		if err == nil {
			rec.Forced = true
			return r.accept(ctx, checkpoint, s, s, st, cands[best], built, rec)
		}
		if err := r.eng.Restore(ctx, checkpoint, true); err != nil {
			return nil, fmt.Errorf("restore after step %d: %w", s.Index, err)
		}
	}
	st.recorded = s.BodiesAfter
	if err := r.eng.Forget(ctx, checkpoint); err != nil {
		return nil, fmt.Errorf("drop checkpoint after step %d: %w", s.Index, err)
	}
	return nil, r.failure(s, rec)
}

func (r *Runner) accept(ctx context.Context, checkpoint int, s, gated timeline.Step, st *state, cand translate.Candidate, built map[string]sc.Measurement, rec *report.StepRecord) ([]sc.Command, error) {
	if err := r.eng.Forget(ctx, checkpoint); err != nil {
		return nil, fmt.Errorf("drop checkpoint after step %d: %w", s.Index, err)
	}
	rec.Construction = cand.Label
	if s.Entity == "Sketch" {
		if st.planNote != "" {
			rec.Construction += ": " + st.planNote
		}
		rec.Construction += r.sketchSummary(ctx, s)
		st.keepCurveIDs(s)
		rec.Missing = st.missing(cand)
		if len(rec.Missing) > 0 {
			rec.Construction += "; MISSING: " + strings.Join(rec.Missing, "; ")
		}
	}
	rec.Frozen = cand.Frozen
	cmds := st.applied
	if cand.Lift {
		cmds = st.lifted
	}
	if len(st.refused) > 0 {
		rec.Construction += "; refused by SolidCraft and left out: " + strings.Join(st.refused, "; ")
	}
	if note := r.noteFor(s, cand, st); note != nil {
		rec.Note = note
		cmds = append(append([]sc.Command(nil), cmds...), r.annotate(ctx, s, *note)...)
	}
	st.frozen = st.frozen || cand.Frozen
	st.recorded = gated.BodiesAfter
	for name, m := range built {
		st.built[name] = m
	}
	return cmds, nil
}

// noteFor describes a step that is not a plain exact build: a frozen step or an accepted difference.
func (r *Runner) noteFor(s timeline.Step, cand translate.Candidate, st *state) *report.Note {
	var note *report.Note
	switch {
	case cand.Frozen:
		note = &report.Note{Kind: string(report.Frozen), Reason: "SolidCraft cannot build this step; Fusion's own geometry is joined in and does not follow parameter changes",
			Details: []string{cand.Label}}
	case st.note != nil:
		note = &report.Note{Kind: string(report.Differs), Reason: functionalReason()}
	default:
		return nil
	}
	if st.note != nil {
		for _, d := range st.note.diffs {
			note.Details = append(note.Details, "outside the strict tolerance: "+d.String())
		}
		st.inherited = append(st.inherited, st.note.diffs...)
	}
	return note
}

func (r *Runner) override(s timeline.Step) (timeline.Step, bool) {
	if r.opts.Frozen == nil {
		return s, false
	}
	return r.opts.Frozen.Override(s)
}

// frozenCandidate offers Fusion's own geometry for the step, tried only after every built candidate failed.
func (r *Runner) frozenCandidate(s timeline.Step, st *state, haveOver bool) (translate.Candidate, bool) {
	if r.opts.Frozen == nil || !haveOver {
		return translate.Candidate{}, false
	}
	delta, ok := r.opts.Frozen.Delta(s.Index)
	if !ok {
		return translate.Candidate{}, false
	}
	created, changed := timeline.Delta(st.recorded, s.BodiesAfter)
	if len(created) != 0 || len(changed) != 1 {
		return translate.Candidate{}, false
	}
	return translate.FrozenCandidate(s, changed[0], delta)
}

func (r *Runner) failure(s timeline.Step, rec *report.StepRecord) error {
	if len(rec.Candidates) == 0 {
		return fmt.Errorf("step %d %s (%s): the translator offered no candidate", s.Index, s.Name, s.Entity)
	}
	last := rec.Candidates[len(rec.Candidates)-1]
	if last.Error != "" {
		return fmt.Errorf("step %d %s (%s): candidate %q failed: %s", s.Index, s.Name, s.Entity, last.Label, last.Error)
	}
	return fmt.Errorf("step %d %s (%s): candidate %q built a different shape: %w", s.Index, s.Name, s.Entity, last.Label, &gate.Failure{Diffs: last.Diffs})
}

func sketchRecords(d timeline.Design) map[string]timeline.SketchRecord {
	out := map[string]timeline.SketchRecord{}
	for _, s := range d.Steps {
		if s.Entity != "Sketch" {
			continue
		}
		if rec, err := s.Sketch(); err == nil {
			out[rec.Name] = rec
		}
	}
	return out
}

func (st *state) keepCurveIDs(s timeline.Step) {
	sketch, err := s.Sketch()
	if err != nil {
		return
	}
	if st.sketchCurveIDs == nil {
		st.sketchCurveIDs = map[string][]string{}
	}
	st.sketchCurveIDs[sketch.Name] = st.curveIDs
}
