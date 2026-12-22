package scmcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/sc"
)

func (s *Session) call(ctx context.Context, id string, params map[string]any) (json.RawMessage, error) {
	if params == nil {
		params = map[string]any{}
	}
	return s.Tool(ctx, "call_command", map[string]any{"id": id, "params": params})
}

// Apply runs one command. A refusal returns *sc.CommandError and leaves the design unchanged.
func (s *Session) Apply(ctx context.Context, c sc.Command) (sc.Reply, error) {
	raw, err := s.call(ctx, c.ID, c.Params)
	if err != nil {
		var tool *ToolError
		if errors.As(err, &tool) {
			return sc.Reply{}, &sc.CommandError{Command: c.ID, Message: tool.Text}
		}
		return sc.Reply{}, err
	}
	var r sc.Reply
	if err := json.Unmarshal(raw, &r); err != nil {
		return sc.Reply{}, fmt.Errorf("decode %s reply: %w", c.ID, err)
	}
	r.Raw = raw
	return r, nil
}

func (s *Session) Checkpoint(ctx context.Context) (int, error) {
	raw, err := s.call(ctx, "edit.checkpoint", nil)
	if err != nil {
		return 0, err
	}
	var r struct {
		Checkpoint int `json:"checkpoint"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return 0, fmt.Errorf("decode edit.checkpoint reply: %w", err)
	}
	return r.Checkpoint, nil
}

// Restore goes back to the checkpoint. With keep the checkpoint stays for another try.
func (s *Session) Restore(ctx context.Context, id int, keep bool) error {
	_, err := s.call(ctx, "edit.restore_checkpoint", map[string]any{"checkpoint": id, "keep": keep})
	return err
}

func (s *Session) Forget(ctx context.Context, id int) error {
	_, err := s.call(ctx, "edit.restore_checkpoint", map[string]any{"checkpoint": id, "forget": true})
	return err
}

// BodyNames lists every body in the design.
func (s *Session) BodyNames(ctx context.Context) ([]string, error) {
	raw, err := s.Tool(ctx, "measure", map[string]any{"names_only": true})
	if err != nil {
		return nil, err
	}
	var r struct {
		Bodies []struct {
			Name string `json:"name"`
		} `json:"bodies"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("decode measure names: %w", err)
	}
	names := make([]string, len(r.Bodies))
	for i, b := range r.Bodies {
		names[i] = b.Name
	}
	return names, nil
}

// Measure measures the named bodies at full precision.
func (s *Session) Measure(ctx context.Context, bodies []string) ([]sc.Measurement, error) {
	if len(bodies) == 0 {
		return nil, nil
	}
	raw, err := s.Tool(ctx, "execute", map[string]any{"command": "inspect.measure", "params": map[string]any{"bodies": bodies}})
	if err != nil {
		return nil, err
	}
	var r struct {
		Bodies []sc.Measurement `json:"bodies"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("decode measure: %w", err)
	}
	return r.Bodies, nil
}

func (s *Session) topology(ctx context.Context, body string) (json.RawMessage, error) {
	return s.Tool(ctx, "body_topology", map[string]any{"body": body})
}

func (s *Session) Faces(ctx context.Context, body string) ([]sc.Face, error) {
	raw, err := s.topology(ctx, body)
	if err != nil {
		return nil, err
	}
	var r struct {
		Faces []sc.Face `json:"faces"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("decode faces of %s: %w", body, err)
	}
	return r.Faces, nil
}

func (s *Session) Edges(ctx context.Context, body string) ([]sc.Edge, error) {
	raw, err := s.topology(ctx, body)
	if err != nil {
		return nil, err
	}
	var r struct {
		Edges []sc.Edge `json:"edges"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("decode edges of %s: %w", body, err)
	}
	return r.Edges, nil
}

// Profiles lists the closed regions of a sketch.
func (s *Session) Profiles(ctx context.Context, sketch string) ([]sc.Profile, error) {
	raw, err := s.Tool(ctx, "inspect_design", map[string]any{"timeline": false, "bodies": false})
	if err != nil {
		return nil, err
	}
	var r struct {
		Sketches []struct {
			Name       string       `json:"name"`
			Profiles   []sc.Profile `json:"profiles"`
			WorldPlane struct {
				Origin geom.Vec3 `json:"origin"`
				XDir   geom.Vec3 `json:"x_dir"`
				YDir   geom.Vec3 `json:"y_dir"`
			} `json:"world_plane"`
		} `json:"sketches"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return nil, fmt.Errorf("decode sketches: %w", err)
	}
	for _, sk := range r.Sketches {
		if sk.Name != sketch {
			continue
		}
		plane := sk.WorldPlane
		for i := range sk.Profiles {
			c := sk.Profiles[i].Centroid
			for axis := 0; axis < 3; axis++ {
				sk.Profiles[i].World[axis] = plane.Origin[axis] + c[0]*plane.XDir[axis] + c[1]*plane.YDir[axis]
			}
		}
		return sk.Profiles, nil
	}
	return nil, fmt.Errorf("sketch %q is not in the SolidCraft design", sketch)
}

// EdgeGeometry measures one edge of a body.
func (s *Session) EdgeGeometry(ctx context.Context, body string, index int) (sc.EdgeGeometry, error) {
	raw, err := s.Tool(ctx, "measure", map[string]any{"items": []map[string]any{{"type": "edge", "body": body, "index": index}}})
	if err != nil {
		return sc.EdgeGeometry{}, err
	}
	var r struct {
		Items []sc.EdgeGeometry `json:"items"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return sc.EdgeGeometry{}, fmt.Errorf("decode edge measure: %w", err)
	}
	if len(r.Items) != 1 {
		return sc.EdgeGeometry{}, fmt.Errorf("measure of edge %d of %s returned %d items", index, body, len(r.Items))
	}
	return r.Items[0], nil
}

// SketchID returns the feature id SolidCraft gave a sketch.
func (s *Session) SketchID(ctx context.Context, sketch string) (int, error) {
	raw, err := s.Tool(ctx, "inspect_design", map[string]any{"timeline": false, "bodies": false})
	if err != nil {
		return 0, err
	}
	var r struct {
		Sketches []struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
		} `json:"sketches"`
	}
	if err := json.Unmarshal(raw, &r); err != nil {
		return 0, fmt.Errorf("decode sketches: %w", err)
	}
	for _, sk := range r.Sketches {
		if sk.Name == sketch {
			return sk.ID, nil
		}
	}
	return 0, fmt.Errorf("sketch %q is not in the SolidCraft design", sketch)
}
