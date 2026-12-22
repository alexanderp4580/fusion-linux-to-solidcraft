package translate

import (
	"context"
	"fmt"
	"math"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
)

type thread struct{}

func (thread) Entity() string { return "ThreadFeature" }

const (
	threadRadiusSlackMm = 0.25
	threadTieMm         = 0.001
)

func (thread) Translate(ctx context.Context, w World, s timeline.Step) (Plan, error) {
	th, err := s.Thread()
	if err != nil {
		return Plan{}, err
	}
	_, changed := timeline.Delta(w.Recorded(), s.BodiesAfter)
	if len(changed) != 1 {
		return Plan{}, unsupported(s, fmt.Sprintf("a thread that changes %d recorded bodies", len(changed)))
	}
	body := changed[0]
	built, err := w.Faces(ctx, body)
	if err != nil {
		return Plan{}, err
	}
	faces := threadFaces(th, built)
	if len(faces) != 1 {
		return Plan{}, unsupported(s, fmt.Sprintf("%d cylinders of %s fit thread %s, need one", len(faces), body, th.Thread.Designation))
	}
	params := map[string]any{"faces": []map[string]any{{"body": body, "point": faces[0].Point}},
		"designation": th.Thread.Designation, "modeled": th.X.Props.Modeled, "name": s.Name}
	if th.Thread.Class != "" {
		params["class"] = th.Thread.Class
	}
	if th.Thread.FullLength != "True" {
		params["length"] = th.Thread.Length.Expression
		params["offset"] = th.Thread.Offset.Expression
	}
	return single(fmt.Sprintf("thread %s on %s", th.Thread.Designation, body), cmd("solid.thread", params)), nil
}

func threadFaces(th timeline.Thread, built []sc.Face) []sc.Face {
	info := th.X.Props.Info
	major, minor := info.MajorCm*5, info.MinorCm*5
	nominal := major
	if info.Internal {
		nominal = minor
	}
	var best []sc.Face
	closest := math.Inf(1)
	for _, f := range built {
		if f.Cylinder == nil || f.Cylinder.Radius < minor-threadRadiusSlackMm || f.Cylinder.Radius > major+threadRadiusSlackMm {
			continue
		}
		score := math.Abs(f.Cylinder.Radius-nominal) + axialDistance(f, th.FacePoints)
		switch {
		case score < closest-threadTieMm:
			best, closest = []sc.Face{f}, score
		case score <= closest+threadTieMm:
			best = append(best, f)
		}
	}
	return best
}

func axialDistance(f sc.Face, points []geom.Vec3) float64 {
	if len(points) == 0 {
		return 0
	}
	axis := f.Cylinder.Axis.Unit()
	sum := 0.0
	for _, p := range points {
		sum += p.Sub(f.Point).Dot(axis)
	}
	return math.Abs(sum) / float64(len(points))
}
