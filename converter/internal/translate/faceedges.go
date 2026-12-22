package translate

import (
	"context"
	"fmt"
	"math"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/sc"
)

const onPlaneTol = 1e-3

// faceEdges lists the edges of the one planar face through the point. SolidCraft reports no face of an edge,
// so the edges are the ones that lie in the plane, and a second plane through the point makes the face unknown.
func faceEdges(ctx context.Context, w World, body string, point geom.Vec3) ([]int, error) {
	faces, err := w.Faces(ctx, body)
	if err != nil {
		return nil, err
	}
	var planes []sc.Face
	for _, f := range faces {
		if f.SurfaceType == "plane" && inPlane(f, point) {
			planes = append(planes, f)
		}
	}
	if len(planes) != 1 {
		return nil, fmt.Errorf("%d planar faces of %s pass through %v, need one", len(planes), body, point)
	}
	edges, err := w.Edges(ctx, body)
	if err != nil {
		return nil, err
	}
	var out []int
	for _, e := range edges {
		if inPlane(planes[0], e.Start) && inPlane(planes[0], e.Mid) && inPlane(planes[0], e.End) {
			out = append(out, e.Index)
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no edge of %s lies in the face through %v", body, point)
	}
	return out, nil
}

func inPlane(f sc.Face, p geom.Vec3) bool {
	return math.Abs(p.Sub(f.Point).Dot(f.PlaneNormal.Unit())) <= onPlaneTol
}
