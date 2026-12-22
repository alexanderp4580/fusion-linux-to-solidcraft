package timeline

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"fusionexport/converter/internal/geom"
)

type trackedBody struct {
	record Body
	name   string
}

// uniqueBodyNames adds a count to body names that repeat, because SolidCraft gets no components to tell them apart.
func uniqueBodyNames(raw []byte) ([]byte, error) {
	var design map[string]any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	if err := decoder.Decode(&design); err != nil {
		return nil, fmt.Errorf("decode timeline: %w", err)
	}
	steps, _ := design["timeline"].([]any)
	if !slices.ContainsFunc(steps, repeatsAName) {
		return raw, nil
	}
	var live []trackedBody
	for _, item := range steps {
		step, ok := item.(map[string]any)
		if !ok {
			continue
		}
		after := track(live, bodyEntries(step))
		parent, _ := step["parent_component"].(string)
		r := renamer{before: live, after: after, parent: parent}
		for key, value := range step {
			if key != "bodies_after" {
				r.walk(value)
			}
		}
		if len(after) > 0 {
			live = after
		}
	}
	return json.Marshal(design)
}

func bodyEntries(step map[string]any) []map[string]any {
	list, _ := step["bodies_after"].([]any)
	var out []map[string]any
	for _, item := range list {
		if b, ok := item.(map[string]any); ok && text(b, "name") != "" {
			out = append(out, b)
		}
	}
	return out
}

func repeatsAName(step any) bool {
	m, _ := step.(map[string]any)
	seen := map[string]bool{}
	for _, b := range bodyEntries(m) {
		if seen[text(b, "name")] {
			return true
		}
		seen[text(b, "name")] = true
	}
	return false
}

func text(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

func decodeBody(m map[string]any) Body {
	var b Body
	raw, err := json.Marshal(m)
	if err == nil {
		_ = json.Unmarshal(raw, &b)
	}
	return b
}

func unmoved(a, b Body) bool { return !differs(a, b) && a.CenterOfMass.MaxDiff(b.CenterOfMass) <= 1e-6 }

// track renames the entries in place and returns them with their original records.
func track(live []trackedBody, entries []map[string]any) []trackedBody {
	out := make([]trackedBody, len(entries))
	taken := make([]bool, len(live))
	for i, entry := range entries {
		out[i].record = decodeBody(entry)
	}
	sameOwner := func(a, b Body) bool { return a.Name == b.Name && a.Component == b.Component }
	for _, same := range []func(a, b Body) bool{
		func(a, b Body) bool { return sameOwner(a, b) && unmoved(a, b) },
		sameOwner,
		func(a, b Body) bool { return a.Component != b.Component && unmoved(a, b) },
	} {
		for i := range out {
			if out[i].name != "" {
				continue
			}
			if at := closest(live, taken, out[i].record, same); at >= 0 {
				out[i].name, taken[at] = live[at].name, true
			}
		}
	}
	for i := range out {
		if out[i].name == "" {
			out[i].name = freeName(out[i].record.Name, out)
		}
		entries[i]["name"] = out[i].name
	}
	return out
}

func closest(live []trackedBody, taken []bool, b Body, same func(a, b Body) bool) int {
	best := -1
	for i, old := range live {
		if !taken[i] && same(old.record, b) && (best < 0 || old.record.CenterOfMass.Dist(b.CenterOfMass) < live[best].record.CenterOfMass.Dist(b.CenterOfMass)) {
			best = i
		}
	}
	return best
}

func freeName(name string, used []trackedBody) string {
	candidate := name
	for n := 2; slices.ContainsFunc(used, func(t trackedBody) bool { return t.name == candidate }); n++ {
		candidate = fmt.Sprintf("%s #%d", name, n)
	}
	return candidate
}

type renamer struct {
	before, after []trackedBody
	parent        string
}

func (r renamer) walk(value any) {
	switch v := value.(type) {
	case []any:
		for _, item := range v {
			r.walk(item)
		}
	case map[string]any:
		r.object(v)
	}
}

func (r renamer) object(m map[string]any) {
	if _, record := m["volume_mm3"]; record && text(m, "name") != "" {
		m["name"] = r.nameOf(text(m, "name"), m)
		return
	}
	if name := text(m, "body"); name != "" {
		m["body"] = r.nameOf(name, m)
	}
	for key, value := range m {
		if key == "delete_face_context" {
			r.faceContext(value)
			continue
		}
		r.walk(value)
	}
}

// nameOf picks the body a reference means by its component, else by the point it names.
func (r renamer) nameOf(name string, ref map[string]any) string {
	component := text(ref, "component")
	var found []trackedBody
	for _, t := range slices.Concat(r.before, r.after) {
		if t.record.Name == name && (component == "" || t.record.Component == component) {
			found = append(found, t)
		}
	}
	if len(found) == 0 {
		return name
	}
	at := decodeBody(ref).CenterOfMass
	own := func(t trackedBody) bool { return t.record.Component == r.parent }
	slices.SortStableFunc(found, func(a, b trackedBody) int { return cmp.Compare(rank(own(a)), rank(own(b))) })
	if p := decodeRef(ref); p.Point != nil {
		if i := slices.IndexFunc(found, func(t trackedBody) bool { return t.record.BBox.Contains(*p.Point, 1e-3) }); i >= 0 {
			return found[i].name
		}
	} else if _, record := ref["center_of_mass"]; record {
		return slices.MinFunc(found, func(a, b trackedBody) int {
			return cmp.Compare(a.record.CenterOfMass.Dist(at), b.record.CenterOfMass.Dist(at))
		}).name
	}
	return found[0].name
}

func rank(preferred bool) int {
	if preferred {
		return 0
	}
	return 1
}

func (r renamer) faceContext(value any) {
	context, _ := value.(map[string]any)
	for _, side := range context {
		bodies, ok := side.(map[string]any)
		if !ok {
			continue
		}
		renamedKeys := map[string]any{}
		for key, faces := range bodies {
			r.walk(faces)
			if component, name, ok := strings.Cut(key, "/"); ok {
				key = component + "/" + r.nameOf(name, map[string]any{"component": component})
			}
			renamedKeys[key] = faces
		}
		clear(bodies)
		maps.Copy(bodies, renamedKeys)
	}
}

type pointRef struct {
	Point *geom.Vec3 `json:"point"`
}

func decodeRef(m map[string]any) pointRef {
	var p pointRef
	raw, err := json.Marshal(m)
	if err == nil {
		_ = json.Unmarshal(raw, &p)
	}
	return p
}
