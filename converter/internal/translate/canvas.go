package translate

import (
	"context"

	"fusionexport/converter/internal/timeline"
)

// canvas has no SolidCraft meaning. The gate proves that it changed no body.
type canvas struct{}

func (canvas) Entity() string { return "Canvas" }

func (canvas) Translate(_ context.Context, _ World, _ timeline.Step) (Plan, error) {
	return single("canvas image: no geometry"), nil
}
