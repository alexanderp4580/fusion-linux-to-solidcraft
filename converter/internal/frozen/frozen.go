// Package frozen reads Fusion's own geometry for steps SolidCraft cannot build, and the reference measurements that follow them.
package frozen

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/timeline"
	"fusionexport/converter/internal/translate"
)

type part struct {
	Path   string   `json:"path"`
	Bodies []string `json:"bodies"`
}

type stepEntry struct {
	Added   *part `json:"added"`
	Removed *part `json:"removed"`
}

type reference struct {
	Volume       float64   `json:"volume_mm3"`
	Area         float64   `json:"area_mm2"`
	CenterOfMass geom.Vec3 `json:"center_of_mass"`
	BBox         geom.BBox `json:"bbox_mm"`
}

type manifest struct {
	Steps      map[string]stepEntry            `json:"steps"`
	References map[string]map[string]reference `json:"references"`
}

// Source answers for one design.
type Source struct {
	dir string
	m   manifest
}

// Load reads <dir>/<design>/manifest.json. A missing file is an error: the caller asked for frozen steps.
func Load(dir, design string) (*Source, error) {
	folder := filepath.Join(dir, design)
	raw, err := os.ReadFile(filepath.Join(folder, "manifest.json"))
	if err != nil {
		return nil, fmt.Errorf("frozen manifest: %w", err)
	}
	var m manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, fmt.Errorf("frozen manifest %s: %w", folder, err)
	}
	return &Source{dir: folder, m: m}, nil
}

// Delta returns the geometry Fusion's step added and removed.
func (s *Source) Delta(step int) (translate.Frozen, bool) {
	entry, ok := s.m.Steps[strconv.Itoa(step)]
	if !ok {
		return translate.Frozen{}, false
	}
	return translate.Frozen{Added: s.part(entry.Added), Removed: s.part(entry.Removed)}, true
}

func (s *Source) part(p *part) *translate.Part {
	if p == nil {
		return nil
	}
	return &translate.Part{Path: filepath.Join(s.dir, p.Path), Bodies: p.Bodies}
}

// Override replaces the recorded values of the bodies that have a reference measurement with those references.
// SolidCraft measured Fusion's exported STEP of the step, so the comparison has the same instrument on both sides.
func (s *Source) Override(step timeline.Step) (timeline.Step, bool) {
	refs, ok := s.m.References[strconv.Itoa(step.Index)]
	if !ok {
		return step, false
	}
	bodies := append([]timeline.Body(nil), step.BodiesAfter...)
	var volume, area float64
	for i, b := range bodies {
		if r, ok := refs[b.Name]; ok {
			bodies[i].Volume, bodies[i].Area, bodies[i].CenterOfMass, bodies[i].BBox = r.Volume, r.Area, r.CenterOfMass, r.BBox
		}
		if bodies[i].Solid && bodies[i].Visible {
			volume += bodies[i].Volume
			area += bodies[i].Area
		}
	}
	step.BodiesAfter = bodies
	step.State.Volume, step.State.Area = volume, area
	return step, true
}
