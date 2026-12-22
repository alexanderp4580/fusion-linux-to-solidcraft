// Package translate turns one recorded Fusion step into candidate SolidCraft command lists.
// It reads the recorded step and a read-only view of the built design, and it never applies a command.
package translate

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"fusionexport/converter/internal/identity"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
)

var ErrUnsupported = errors.New("no translator supports this recorded step")

// Unsupported says what about a step the translators cannot build.
type Unsupported struct {
	Step   int
	Name   string
	Entity string
	Reason string
}

func (u *Unsupported) Error() string {
	return fmt.Sprintf("step %d %s (%s): %s", u.Step, u.Name, u.Entity, u.Reason)
}

func (u *Unsupported) Unwrap() error { return ErrUnsupported }

func unsupported(s timeline.Step, reason string) error {
	return &Unsupported{Step: s.Index, Name: s.Name, Entity: s.Entity, Reason: reason}
}

// World is the read-only view of the built design that a translator may use. The runner fills it from the engine.
type World interface {
	identity.EdgeSource
	Recorded() []timeline.Body
	SketchRecord(name string) (timeline.SketchRecord, bool)
	SketchID(ctx context.Context, sketch string) (int, error)
	CurveID(sketch string, index int) string
	Profiles(ctx context.Context, sketch string) ([]sc.Profile, error)
	Faces(ctx context.Context, body string) ([]sc.Face, error)
	FeatureName(ctx context.Context, id int) (string, error)
}

// Candidate is one way to build the step. The report names the construction by Label.
type Candidate struct {
	Label    string
	Commands []sc.Command
	Frozen   bool
	Missing  []string
	// Sketch, when set, makes the runner build the candidate in phases (see SketchPlan) instead of applying Commands.
	Sketch *SketchPlan
	// Lift marks a candidate the runner builds in steps: it takes the blend features off the moved faces, applies Commands, then re-applies them.
	Lift bool
	// LockSketch names a sketch Fusion has fully constrained: the runner locks what is still loose before finishing it.
	LockSketch string
}

// Plan lists the candidates in order. A deferred plan builds nothing and says why: the step is not rebuilt yet,
// and the report must never call such a step exact.
type Plan struct {
	Candidates []Candidate
	Deferred   string
}

type Translator interface {
	Entity() string
	Translate(ctx context.Context, w World, s timeline.Step) (Plan, error)
}

type Registry struct{ byEntity map[string]Translator }

func NewRegistry() *Registry {
	r := &Registry{byEntity: map[string]Translator{}}
	for _, t := range []Translator{canvas{}, sketch{}, extrude{}, offsetFaces{}, chamfer{}, combine{}, copyPaste{}, deleteFace{}, hole{}, constructionPlane{}, constructionPoint{}, fillet{}, split{}, jointOrigin{}, move{}, shell{}, revolve{}, scale{}, mirror{}, pathPattern{}, rectangularPattern{}, draft{}, thread{}, loft{}, assembly{"Occurrence"}, assembly{"Joint"}, assembly{"Snapshot"}, assembly{"CutPasteBody"}} {
		r.byEntity[t.Entity()] = t
	}
	return r
}

func (r *Registry) Lookup(s timeline.Step) (Translator, error) {
	if t, ok := r.byEntity[s.Entity]; ok {
		return t, nil
	}
	return nil, unsupported(s, "no translator for this entity")
}

func (r *Registry) Entities() []string {
	out := make([]string, 0, len(r.byEntity))
	for name := range r.byEntity {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

func single(label string, cmds ...sc.Command) Plan {
	return Plan{Candidates: []Candidate{{Label: label, Commands: cmds}}}
}

func cmd(id string, params map[string]any) sc.Command { return sc.Command{ID: id, Params: params} }

// facePoints lists one point on every built face of every group.
func facePoints(built []sc.Face, groups [][]int) [][]float64 {
	byIndex := make(map[int]sc.Face, len(built))
	for _, f := range built {
		byIndex[f.Index] = f
	}
	var points [][]float64
	for _, group := range groups {
		for _, idx := range group {
			p := byIndex[idx].Point
			points = append(points, p[:])
		}
	}
	return points
}
