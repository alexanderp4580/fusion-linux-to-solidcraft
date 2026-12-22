package runner

import (
	"context"
	"encoding/json"
	"fmt"

	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
	"fusionexport/converter/internal/translate"
)

type constrained struct {
	ID    string `json:"id"`
	Fully *bool  `json:"fully_constrained"`
}

func (r *Runner) looseIDs(ctx context.Context, sketch string) ([]string, error) {
	reply, err := r.eng.Apply(ctx, sc.Command{ID: "sketch.inspect", Params: map[string]any{"sketch": sketch}})
	if err != nil {
		return nil, err
	}
	var doc struct {
		Fully  *bool         `json:"fully_constrained"`
		Curves []constrained `json:"curves"`
		Points []constrained `json:"points"`
	}
	if err := json.Unmarshal(reply.Raw, &doc); err != nil {
		return nil, fmt.Errorf("decode sketch.inspect: %w", err)
	}
	if doc.Fully == nil || *doc.Fully {
		return nil, nil
	}
	var ids []string
	for _, item := range append(doc.Curves, doc.Points...) {
		if item.Fully != nil && !*item.Fully {
			ids = append(ids, item.ID)
		}
	}
	return ids, nil
}

// lockLoose holds in place what Fusion has fully constrained and no converted constraint holds.
func (r *Runner) lockLoose(ctx context.Context, st *state, sketch string) error {
	ids, err := r.looseIDs(ctx, sketch)
	if err != nil || len(ids) == 0 {
		return err
	}
	fix := sc.Command{ID: "sketch.constraint.fix", Params: map[string]any{"entities": ids, "fixed": true}, Optional: true}
	_, kept, err := r.applyWithRetry(ctx, fix)
	if err != nil {
		st.refused = append(st.refused, refusal(fix, err))
		return nil
	}
	st.applied = append(st.applied, kept)
	locked := fmt.Sprintf("%d loose curves and points locked", len(ids))
	st.addNote(locked)
	st.gaps = append(st.gaps, locked)
	return nil
}

func (st *state) addNote(note string) {
	if st.planNote != "" {
		st.planNote += "; "
	}
	st.planNote += note
}

// runOrDraw runs a generator and, when SolidCraft cannot reproduce Fusion's curves with it, draws those curves locked.
func (r *Runner) runOrDraw(ctx context.Context, st *state, rec timeline.SketchRecord, g translate.Generator, curves, points map[string]string, known map[string]bool) error {
	failure := r.runGenerator(ctx, st, rec, g, curves, points, known)
	if failure == nil || g.Drawn == nil {
		return failure
	}
	for _, c := range g.Drawn.Commands {
		_, kept, err := r.applyWithRetry(ctx, c)
		if err != nil {
			return fmt.Errorf("%w; drawing its curves: %w", failure, err)
		}
		st.applied = append(st.applied, kept)
	}
	for token, id := range g.Drawn.Curves {
		curves[token], known[id] = id, true
	}
	for token, id := range g.Drawn.Points {
		points[token] = id
	}
	st.drawn = append(st.drawn, fmt.Sprintf("%s drawn and locked (%v)", g.Name, failure))
	return nil
}
