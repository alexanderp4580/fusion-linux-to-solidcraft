package runner

import (
	"context"
	"encoding/json"

	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
	"fusionexport/converter/internal/translate"
)

// world answers a translator's questions from the engine and remembers each answer for the step.
type world struct {
	Engine
	recorded []timeline.Body
	sketches map[string]timeline.SketchRecord
	curveIDs map[string][]string
	faces    map[string][]sc.Face
	features map[int]string
}

func newWorld(e Engine, st *state) *world {
	return &world{Engine: e, recorded: st.recorded, sketches: st.sketches, curveIDs: st.sketchCurveIDs, faces: map[string][]sc.Face{}}
}

// CurveID is the id the built sketch gave a recorded curve: a phased sketch takes ids from SolidCraft.
func (w *world) CurveID(sketch string, index int) string {
	if ids := w.curveIDs[sketch]; index < len(ids) && ids[index] != "" {
		return ids[index]
	}
	return translate.CurveIDs(w.sketches[sketch])[index]
}

func (w *world) SketchRecord(name string) (timeline.SketchRecord, bool) {
	rec, ok := w.sketches[name]
	return rec, ok
}

// FeatureName returns the SolidCraft timeline feature with the id that a built face name carries (F<id>:...).
func (w *world) FeatureName(ctx context.Context, id int) (string, error) {
	if w.features == nil {
		reply, err := w.Engine.Apply(ctx, sc.Command{ID: "document.inspect", Params: map[string]any{"timeline": true}})
		if err != nil {
			return "", err
		}
		var doc struct {
			Timeline []struct {
				ID   int    `json:"id"`
				Name string `json:"name"`
			} `json:"timeline"`
		}
		if err := json.Unmarshal(reply.Raw, &doc); err != nil {
			return "", err
		}
		w.features = map[int]string{}
		for _, f := range doc.Timeline {
			w.features[f.ID] = f.Name
		}
	}
	return w.features[id], nil
}

func (w *world) Recorded() []timeline.Body { return w.recorded }

func (w *world) Faces(ctx context.Context, body string) ([]sc.Face, error) {
	if cached, ok := w.faces[body]; ok {
		return cached, nil
	}
	faces, err := w.Engine.Faces(ctx, body)
	if err != nil {
		return nil, err
	}
	w.faces[body] = faces
	return faces, nil
}
