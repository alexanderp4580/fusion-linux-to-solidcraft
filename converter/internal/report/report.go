// Package report holds the step report: one record per Fusion step, with its verdict and evidence.
package report

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"fusionexport/converter/internal/gate"
	"fusionexport/converter/internal/sc"
)

type Verdict string

const (
	Exact             Verdict = "exact"
	Failed            Verdict = "failed"
	Unsupported       Verdict = "unsupported"
	SkippedSuppressed Verdict = "skipped-suppressed"
	RolledBack        Verdict = "rolled-back"
	NotReached        Verdict = "not-reached"
	SketchOnly        Verdict = "sketch-only"
	Deferred          Verdict = "deferred"
	GeometryExact     Verdict = "geometry-exact"
	Frozen            Verdict = "frozen"
	Differs           Verdict = "differs"
	Incomplete        Verdict = "incomplete"
	Forced            Verdict = "forced"
	DiffersResult     Verdict = "differs-from-fusion"
	FrozenResult      Verdict = "frozen-exact"
)

type CandidateRecord struct {
	Label string      `json:"label"`
	Error string      `json:"error,omitempty"`
	Diffs []gate.Diff `json:"diffs,omitempty"`
}

type StepRecord struct {
	Index        int               `json:"index"`
	Name         string            `json:"name"`
	Entity       string            `json:"entity"`
	Verdict      Verdict           `json:"verdict"`
	Milliseconds int64             `json:"ms"`
	Construction string            `json:"construction,omitempty"`
	Deferred     string            `json:"deferred,omitempty"`
	Frozen       bool              `json:"frozen,omitempty"`
	Missing      []string          `json:"missing,omitempty"`
	Forced       bool              `json:"forced,omitempty"`
	Note         *Note             `json:"note,omitempty"`
	Commands     []sc.Command      `json:"commands,omitempty"`
	Candidates   []CandidateRecord `json:"candidates,omitempty"`
	Error        string            `json:"error,omitempty"`
}

// Note says how a step differs from Fusion: which steps use Fusion's own geometry, which differ by an accepted amount.
type Note struct {
	Kind    string   `json:"kind"`
	Reason  string   `json:"reason"`
	Details []string `json:"details,omitempty"`
}

type UnsupportedRecord struct {
	Index  int    `json:"index"`
	Name   string `json:"name"`
	Entity string `json:"entity"`
	Reason string `json:"reason"`
}

// Meta says what produced the report: inputs, settings and limits.
type Meta struct {
	Generated      string      `json:"generated"`
	Timeline       string      `json:"timeline"`
	TimelineSHA256 string      `json:"timeline_sha256"`
	CLI            string      `json:"solidcraft_cli"`
	FrozenDir      string      `json:"frozen_dir,omitempty"`
	StopAfter      int         `json:"stop_after"`
	ScFile         string      `json:"sc_file,omitempty"`
	ScSHA256       string      `json:"sc_sha256,omitempty"`
	Partial        bool        `json:"partial,omitempty"`
	ScriptFile     string      `json:"script_file"`
	ScriptCommands int         `json:"script_commands"`
	Strict         Limits      `json:"strict_limits"`
	Functional     Limits      `json:"functional_limits"`
	Parameters     []Parameter `json:"parameters,omitempty"`
}

type Limits struct {
	VolumeAbs, VolumeRel float64
	AreaAbs, AreaRel     float64
	CenterMM, BoxMM      float64
	FaceAreaAbs          float64
	FaceAreaRel          float64
}

type Parameter struct {
	Name       string `json:"name"`
	Expression string `json:"expression"`
}

type Report struct {
	Meta         Meta                `json:"meta"`
	Design       string              `json:"design"`
	Schema       int                 `json:"schema"`
	Result       Verdict             `json:"result"`
	StoppedAt    *int                `json:"stopped_at,omitempty"`
	Milliseconds int64               `json:"ms"`
	Unsupported  []UnsupportedRecord `json:"unsupported,omitempty"`
	Steps        []StepRecord        `json:"steps"`
}

// Count returns how many steps have the verdict.
// BuiltSteps counts the steps that have geometry or a recorded place in the built design.
func (r Report) BuiltSteps() int {
	return r.Count(Exact) + r.Count(Frozen) + r.Count(Differs) + r.Count(Deferred) + r.Count(SketchOnly)
}

func (r Report) Count(v Verdict) int {
	n := 0
	for _, s := range r.Steps {
		if s.Verdict == v {
			n++
		}
	}
	return n
}

func WriteJSON(path string, r Report) error {
	raw, err := json.MarshalIndent(r, "", " ")
	if err != nil {
		return fmt.Errorf("encode report: %w", err)
	}
	return write(path, raw)
}

func WriteMarkdown(path string, r Report) error {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\nResult: **%s** in %d ms. Exact steps: %d of %d.\n\n", r.Design, r.Result, r.Milliseconds, r.Count(Exact), len(r.Steps))
	if r.Meta.Partial {
		fmt.Fprintf(&b, "**Partial design.** %d of %d steps are built; the run stopped at step %s. The `.sc` holds only what was built, plus the sketches after the stop (verdict `sketch-only`). Other steps after the stop are not in it.\n\n", r.BuiltSteps(), len(r.Steps), r.stopLabel())
	}
	b.WriteString(metaSection(r))
	for _, u := range r.Unsupported {
		fmt.Fprintf(&b, "- unsupported: step %d %s (%s): %s\n", u.Index, u.Name, u.Entity, u.Reason)
	}
	b.WriteString("\n| # | Step | Entity | Verdict | ms | Construction |\n|---|---|---|---|---|---|\n")
	for _, s := range r.Steps {
		fmt.Fprintf(&b, "| %d | %s | %s | %s | %d | %s |\n", s.Index, s.Name, s.Entity, s.Verdict, s.Milliseconds, s.Construction)
	}
	b.WriteString(differences(r))
	b.WriteString(rejected(r))
	for _, s := range r.Steps {
		if s.Verdict != Failed && s.Verdict != Unsupported {
			continue
		}
		fmt.Fprintf(&b, "\n## Step %d %s (%s): %s\n\n%s\n", s.Index, s.Name, s.Entity, s.Verdict, s.Error)
		for _, c := range s.Candidates {
			fmt.Fprintf(&b, "\n- candidate %q: %s\n", c.Label, c.Error)
			for _, d := range c.Diffs {
				fmt.Fprintf(&b, "  - %s\n", d)
			}
		}
	}
	return write(path, []byte(b.String()))
}

func write(path string, raw []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create report folder: %w", err)
	}
	return os.WriteFile(path, raw, 0o644)
}

func differences(r Report) string {
	var b strings.Builder
	for _, s := range r.Steps {
		if s.Note == nil {
			continue
		}
		if b.Len() == 0 {
			b.WriteString("\n## Differences from Fusion\n")
		}
		fmt.Fprintf(&b, "\n### Step %d %s (%s): %s\n\n%s\n", s.Index, s.Name, s.Entity, s.Note.Kind, s.Note.Reason)
		for _, d := range s.Note.Details {
			fmt.Fprintf(&b, "- %s\n", d)
		}
	}
	return b.String()
}

func metaSection(r Report) string {
	var b strings.Builder
	m := r.Meta
	b.WriteString("## Converter run\n\n")
	fmt.Fprintf(&b, "- generated: %s\n- Fusion timeline: `%s` (sha256 %s), schema %d\n- SolidCraft design: `%s` (sha256 %s)\n- script: `%s`, %d commands\n- SolidCraft CLI: `%s`\n",
		m.Generated, m.Timeline, m.TimelineSHA256, r.Schema, m.ScFile, m.ScSHA256, m.ScriptFile, m.ScriptCommands, m.CLI)
	if m.FrozenDir != "" {
		fmt.Fprintf(&b, "- frozen geometry folder: `%s`\n", m.FrozenDir)
	}
	if m.StopAfter >= 0 {
		fmt.Fprintf(&b, "- stopped after step %d on request\n", m.StopAfter)
	}
	counts := map[Verdict]int{}
	for _, s := range r.Steps {
		counts[s.Verdict]++
	}
	b.WriteString("\n| Verdict | Steps |\n|---|---|\n")
	for _, v := range []Verdict{Exact, Frozen, Differs, Incomplete, Forced, Deferred, SketchOnly, SkippedSuppressed, RolledBack, Failed, Unsupported, NotReached} {
		if counts[v] > 0 {
			fmt.Fprintf(&b, "| %s | %d |\n", v, counts[v])
		}
	}
	b.WriteString("\n## Limits\n\nA step within the strict limits is `exact`. A step outside them and inside the functional limits is `differs` and is marked in the SolidCraft timeline. A step outside the functional limits stops the run. Later steps inherit the measured excess of earlier `differs` steps.\n\n| | Volume | Area | Centre of mass | Box | Recorded face area |\n|---|---|---|---|---|---|\n")
	fmt.Fprintf(&b, "| strict | %g + %g relative | %g + %g relative | %g mm | %g mm | %g + %g relative |\n", m.Strict.VolumeAbs, m.Strict.VolumeRel, m.Strict.AreaAbs, m.Strict.AreaRel, m.Strict.CenterMM, m.Strict.BoxMM, m.Strict.FaceAreaAbs, m.Strict.FaceAreaRel)
	fmt.Fprintf(&b, "| functional | %g + %g relative | %g + %g relative | %g mm | %g mm | %g + %g relative |\n", m.Functional.VolumeAbs, m.Functional.VolumeRel, m.Functional.AreaAbs, m.Functional.AreaRel, m.Functional.CenterMM, m.Functional.BoxMM, m.Functional.FaceAreaAbs, m.Functional.FaceAreaRel)
	if len(m.Parameters) > 0 {
		b.WriteString("\n## Parameters\n\n| Name | Expression |\n|---|---|\n")
		for _, p := range m.Parameters {
			fmt.Fprintf(&b, "| %s | %s |\n", p.Name, p.Expression)
		}
	}
	b.WriteString("\n")
	return b.String()
}

func rejected(r Report) string {
	var b strings.Builder
	for _, s := range r.Steps {
		if len(s.Candidates) == 0 || s.Verdict == Failed || s.Verdict == Unsupported {
			continue
		}
		if b.Len() == 0 {
			b.WriteString("\n## Candidates tried before the one that was kept\n")
		}
		fmt.Fprintf(&b, "\n### Step %d %s (%s), kept: %s\n\n", s.Index, s.Name, s.Entity, s.Construction)
		for _, c := range s.Candidates {
			fmt.Fprintf(&b, "- rejected %q: %s\n", c.Label, c.Error)
			for _, d := range c.Diffs {
				fmt.Fprintf(&b, "  - %s\n", d)
			}
		}
	}
	return b.String()
}

func (r Report) stopLabel() string {
	if r.StoppedAt == nil {
		return "unknown"
	}
	for _, s := range r.Steps {
		if s.Index == *r.StoppedAt {
			return fmt.Sprintf("%d (%s, %s)", s.Index, s.Name, s.Entity)
		}
	}
	return fmt.Sprint(*r.StoppedAt)
}
