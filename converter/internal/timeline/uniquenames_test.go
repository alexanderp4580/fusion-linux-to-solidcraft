package timeline

import (
	"encoding/json"
	"reflect"
	"testing"
)

func record(component, name, fromX, toX string) string {
	return `{"component":"` + component + `","name":"` + name + `","solid":true,"volume_mm3":` + toX + `,
		"bbox_mm":[[` + fromX + `,0,0],[` + toX + `,1,1]],"center_of_mass":[` + fromX + `,0,0]}`
}

func renamed(t *testing.T, steps ...string) []map[string]any {
	t.Helper()
	raw := []byte(`{"timeline":[`)
	for i, s := range steps {
		if i > 0 {
			raw = append(raw, ',')
		}
		raw = append(raw, s...)
	}
	out, err := uniqueBodyNames(append(raw, `]}`...))
	if err != nil {
		t.Fatal(err)
	}
	var d struct {
		Timeline []map[string]any `json:"timeline"`
	}
	if err := json.Unmarshal(out, &d); err != nil {
		t.Fatal(err)
	}
	return d.Timeline
}

func names(step map[string]any) []string {
	var out []string
	for _, b := range step["bodies_after"].([]any) {
		out = append(out, b.(map[string]any)["name"].(string))
	}
	return out
}

func TestRepeatedBodyNamesGetACount(t *testing.T) {
	both := `"bodies_after":[` + record("Root", "Body1", "0", "2") + `,` + record("Part", "Body1", "10", "12") + `]`
	steps := renamed(t, `{`+both+`}`, `{`+both+`,
		"edge_sets":[{"edge_refs":[{"body":"Body1","point":[11,0,0]},{"body":"Body1","point":[1,0,0]}]}],
		"x":{"inputs":{"targetBody":{"_":"body","body":`+record("Part", "Body1", "10", "12")+`}}}}`)

	if got, want := names(steps[1]), []string{"Body1", "Body1 #2"}; !reflect.DeepEqual(got, want) {
		t.Errorf("bodies = %v, want %v", got, want)
	}
	text, _ := json.Marshal(steps[1]["edge_sets"])
	if want := `[{"edge_refs":[{"body":"Body1 #2","point":[11,0,0]},{"body":"Body1","point":[1,0,0]}]}]`; string(text) != want {
		t.Errorf("edge refs = %s, want %s", text, want)
	}
	target := steps[1]["x"].(map[string]any)["inputs"].(map[string]any)["targetBody"].(map[string]any)["body"].(map[string]any)
	if target["name"] != "Body1 #2" {
		t.Errorf("target = %v, want Body1 #2", target["name"])
	}
}

func TestABodyKeepsItsNameWhenItChangesOrMovesToAnotherComponent(t *testing.T) {
	steps := renamed(t,
		`{"bodies_after":[`+record("Root", "Body1", "0", "2")+`,`+record("Part", "Body1", "10", "12")+`,`+record("Root", "Body8", "20", "22")+`]}`,
		`{"bodies_after":[`+record("Part", "Body1", "10", "13")+`,`+record("Root", "Body1", "0", "2")+`,`+record("Part", "Body2", "20", "22")+`]}`)

	if got, want := names(steps[1]), []string{"Body1 #2", "Body1", "Body8"}; !reflect.DeepEqual(got, want) {
		t.Errorf("bodies = %v, want %v", got, want)
	}
}

func TestADesignWithoutRepeatedNamesIsNotRewritten(t *testing.T) {
	raw := []byte(`{"timeline":[{"bodies_after":[` + record("Root", "Body1", "0", "2") + `]},{"bodies_after":[` + record("Part", "Body2", "0", "2") + `]}]}`)

	out, err := uniqueBodyNames(raw)

	if err != nil || string(out) != string(raw) {
		t.Errorf("out = %s, err = %v, want the input unchanged", out, err)
	}
}

func TestAFaceInsideTwoNamesakesBelongsToTheBodyOfTheStepsComponent(t *testing.T) {
	both := `"bodies_after":[` + record("Plate", "Body1", "0", "20") + `,` + record("Handle", "Body1", "1", "30") + `]`
	steps := renamed(t, `{`+both+`}`, `{`+both+`,"parent_component":"Handle","x":{"faces":[{"body":"Body1","point":[5,0,0]}]}}`)

	text, _ := json.Marshal(steps[1]["x"])
	if want := `{"faces":[{"body":"Body1 #2","point":[5,0,0]}]}`; string(text) != want {
		t.Errorf("faces = %s, want %s", text, want)
	}
}
