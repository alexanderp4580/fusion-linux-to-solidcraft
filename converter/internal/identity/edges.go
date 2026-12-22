package identity

import (
	"context"
	"fmt"
	"math"
	"strings"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
)

const (
	edgeLengthAbs = 5e-6
	edgeLengthRel = 1e-9
	edgePointTol  = 5e-6
)

// ErrUnsupportedCurve names a recorded edge curve type the resolver cannot test a point against.
type ErrUnsupportedCurve struct{ Curve string }

func (e ErrUnsupportedCurve) Error() string {
	return fmt.Sprintf("edge curve type %q is not supported by the edge resolver", e.Curve)
}

// EdgeSource is what the resolver reads from the built design.
type EdgeSource interface {
	Edges(ctx context.Context, body string) ([]sc.Edge, error)
	EdgeGeometry(ctx context.Context, body string, index int) (sc.EdgeGeometry, error)
}

// ResolveEdges returns the built edge indexes for each recorded edge of one body.
// A built edge fits when its length and its curve agree with the record and the recorded point lies on it.
// SolidCraft splits a round edge at the seam vertex of its cylinder, where Fusion keeps one edge: when no single edge fits,
// the built edges on the same circle match as a group if their lengths add up to the recorded length.
// Seam edges (a name without "|") do not exist in Fusion and are dropped.
func ResolveEdges(ctx context.Context, src EdgeSource, body string, recorded []timeline.EdgeRecord) ([][]int, error) {
	built, err := src.Edges(ctx, body)
	if err != nil {
		return nil, err
	}
	picks := make([][]int, len(recorded))
	taken := map[int]int{}
	for i, rec := range recorded {
		group, err := resolveOne(ctx, src, body, built, rec)
		if err != nil {
			return nil, err
		}
		desc := fmt.Sprintf("edge %d of %s (%s, length %.6f, point %v)", i, body, rec.Curve, rec.Length, rec.Point)
		if len(group) == 0 {
			return nil, &NoMatchError{Kind: "edge", Recorded: desc}
		}
		for _, idx := range group {
			if other, dup := taken[idx]; dup {
				return nil, &AmbiguityError{Kind: "edge", Recorded: desc, Candidates: []string{fmt.Sprintf("edge %d is also the match of recorded edge %d", idx, other)}}
			}
			taken[idx] = i
		}
		picks[i] = group
	}
	return picks, nil
}

func resolveOne(ctx context.Context, src EdgeSource, body string, built []sc.Edge, rec timeline.EdgeRecord) ([]int, error) {
	var hits []int
	for _, e := range built {
		if !strings.Contains(e.Name, "|") || !geom.Within(e.Length, rec.Length, edgeLengthAbs, edgeLengthRel) {
			continue
		}
		on, err := lies(ctx, src, body, e, rec)
		if err != nil {
			return nil, err
		}
		if on {
			hits = append(hits, e.Index)
		}
	}
	switch len(hits) {
	case 1:
		return hits, nil
	case 0:
		if rec.Curve == "Circle3D" || rec.Curve == "Arc3D" {
			return circleChain(ctx, src, body, built, rec)
		}
		return nil, nil
	default:
		return nil, &AmbiguityError{Kind: "edge", Recorded: fmt.Sprintf("%s edge of %s at %v", rec.Curve, body, rec.Point), Candidates: edgeNames(hits)}
	}
}

// circleChain collects the built edges that lie on the circle through the recorded point and whose lengths add up to the recorded length.
func circleChain(ctx context.Context, src EdgeSource, body string, built []sc.Edge, rec timeline.EdgeRecord) ([]int, error) {
	var onCircle []sc.Edge
	var circle sc.EdgeGeometry
	for _, e := range built {
		if !strings.Contains(e.Name, "|") {
			continue
		}
		g, err := src.EdgeGeometry(ctx, body, e.Index)
		if err != nil {
			return nil, err
		}
		if !isRound(g) {
			continue
		}
		if len(onCircle) == 0 {
			if !pointOnCircle(rec.Point, g) {
				continue
			}
			circle = g
		} else if !sameCircle(circle, g) {
			continue
		}
		onCircle = append(onCircle, e)
	}
	total := 0.0
	group := make([]int, 0, len(onCircle))
	for _, e := range onCircle {
		total += e.Length
		group = append(group, e.Index)
	}
	if len(group) > 1 && geom.Within(total, rec.Length, edgeLengthAbs*float64(len(group)), edgeLengthRel) {
		return group, nil
	}
	return nil, nil
}

func pointOnCircle(p geom.Vec3, g sc.EdgeGeometry) bool {
	offset := p.Sub(g.Center)
	return math.Abs(offset.Dot(g.Axis.Unit())) <= edgePointTol && math.Abs(offset.Len()-g.Radius) <= edgePointTol
}

// onArc reports whether p lies between the ends of the built arc, on the side of its middle point.
func onArc(p geom.Vec3, e sc.Edge, g sc.EdgeGeometry) bool {
	axis := g.Axis.Unit()
	x := e.Start.Sub(g.Center)
	x = x.Sub(scale(axis, x.Dot(axis))).Unit()
	y := axis.Cross(x)
	angle := func(q geom.Vec3) float64 {
		d := q.Sub(g.Center)
		return math.Atan2(d.Dot(y), d.Dot(x))
	}
	direction := 1.0
	if angle(e.Mid) < 0 {
		direction = -1
	}
	sweep := wrap(angle(e.End) * direction)
	at := wrap(angle(p) * direction)
	slack := edgePointTol / g.Radius
	if at > 2*math.Pi-slack {
		at -= 2 * math.Pi
	}
	return at >= -slack && at <= sweep+slack
}

// wrap maps an angle into [0, 2*pi).
func wrap(a float64) float64 {
	a = math.Mod(a, 2*math.Pi)
	if a < 0 {
		a += 2 * math.Pi
	}
	return a
}

func scale(v geom.Vec3, k float64) geom.Vec3 { return geom.Vec3{v[0] * k, v[1] * k, v[2] * k} }

func sameCircle(a, b sc.EdgeGeometry) bool {
	return a.Center.Dist(b.Center) <= edgePointTol && math.Abs(a.Radius-b.Radius) <= edgePointTol &&
		a.Axis.Unit().Cross(b.Axis.Unit()).Len() <= edgePointTol
}

func lies(ctx context.Context, src EdgeSource, body string, e sc.Edge, rec timeline.EdgeRecord) (bool, error) {
	switch rec.Curve {
	case "Line3D":
		return distanceToSegment(rec.Point, e.Start, e.End) <= edgePointTol, nil
	case "Circle3D", "Arc3D":
		g, err := src.EdgeGeometry(ctx, body, e.Index)
		if err != nil {
			return false, err
		}
		if !isRound(g) {
			return false, nil
		}
		if !pointOnCircle(rec.Point, g) {
			return false, nil
		}
		return rec.Curve == "Circle3D" || onArc(rec.Point, e, g), nil
	case "NurbsCurve3D", "Ellipse3D", "EllipticalArc3D":
		return endsMatch(rec.Ends, e), nil
	default:
		return false, ErrUnsupportedCurve{Curve: rec.Curve}
	}
}

// endsMatch compares the recorded end points with the built ones in either order.
func endsMatch(ends [2]geom.Vec3, e sc.Edge) bool {
	forward := ends[0].Dist(e.Start) <= edgePointTol && ends[1].Dist(e.End) <= edgePointTol
	backward := ends[0].Dist(e.End) <= edgePointTol && ends[1].Dist(e.Start) <= edgePointTol
	return forward || backward
}

func distanceToSegment(p, a, b geom.Vec3) float64 {
	ab := b.Sub(a)
	span := ab.Dot(ab)
	if span == 0 {
		return p.Dist(a)
	}
	t := math.Max(0, math.Min(1, p.Sub(a).Dot(ab)/span))
	return p.Dist(geom.Vec3{a[0] + t*ab[0], a[1] + t*ab[1], a[2] + t*ab[2]})
}

func edgeNames(indexes []int) []string {
	out := make([]string, len(indexes))
	for i, n := range indexes {
		out[i] = fmt.Sprintf("edge %d", n)
	}
	return out
}

func isRound(g sc.EdgeGeometry) bool { return g.Round == "circle" || g.Round == "arc" }
