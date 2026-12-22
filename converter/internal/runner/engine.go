// Package runner walks a Fusion timeline step by step, builds each step in SolidCraft and stops at the first step that is not exact.
package runner

import (
	"context"

	"fusionexport/converter/internal/sc"
)

// Engine is the SolidCraft session the runner drives. scmcp.Session implements it.
type Engine interface {
	Apply(ctx context.Context, c sc.Command) (sc.Reply, error)
	Checkpoint(ctx context.Context) (int, error)
	Restore(ctx context.Context, id int, keep bool) error
	Forget(ctx context.Context, id int) error
	BodyNames(ctx context.Context) ([]string, error)
	Measure(ctx context.Context, bodies []string) ([]sc.Measurement, error)
	Faces(ctx context.Context, body string) ([]sc.Face, error)
	Edges(ctx context.Context, body string) ([]sc.Edge, error)
	EdgeGeometry(ctx context.Context, body string, index int) (sc.EdgeGeometry, error)
	Profiles(ctx context.Context, sketch string) ([]sc.Profile, error)
	SketchID(ctx context.Context, sketch string) (int, error)
}
