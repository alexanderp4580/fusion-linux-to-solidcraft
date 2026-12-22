package identity

import (
	"cmp"
	"fmt"
	"math"
	"slices"
	"sort"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
)

const (
	faceAreaAbs = 1e-5
	faceAreaRel = 1e-7
	faceSurfTol = 1e-6
)

var surfaceKinds = map[string]geom.SurfaceKind{
	"plane": geom.Plane, "cylinder": geom.Cylinder, "cone": geom.Cone,
	"sphere": geom.Sphere, "torus": geom.Torus,
}

// BuiltSurface converts a SolidCraft face to the shared surface type. Unknown kinds become splines.
func BuiltSurface(f sc.Face) geom.Surface {
	kind, ok := surfaceKinds[f.SurfaceType]
	if !ok {
		return geom.Surface{Kind: geom.Spline}
	}
	out := geom.Surface{Kind: kind}
	switch kind {
	case geom.Plane:
		out.Origin, out.Axis = f.Point, f.PlaneNormal
	case geom.Cylinder:
		if f.Cylinder != nil {
			out.Origin, out.Axis, out.Radius = f.Cylinder.Origin, f.Cylinder.Axis, f.Cylinder.Radius
		}
	case geom.Cone:
		if f.Cone != nil {
			out.Apex, out.Axis, out.HalfAngle = f.Cone.Apex, f.Cone.Axis, f.Cone.HalfAngleDeg*math.Pi/180
		}
	}
	return out
}

// SolidCraft stores some analytic faces (an offset arc) as splines and integrates their area numerically,
// which carries an error near 3e-6 mm2 per face. The body totals, which gate.Bodies compares at 1e-9 relative,
// stay the exact check; a face stand-in is only matched by area and box.
const (
	standInAreaAbs = 1e-5
	standInAreaRel = 1e-6
)

func faceFits(rec timeline.FaceRecord, f sc.Face, area geom.AreaLimit, position float64) bool {
	built := BuiltSurface(f)
	if built.Kind == geom.Spline && rec.Surface.Geom().Kind != geom.Spline {
		return geom.Within(f.Area, rec.Area, max(standInAreaAbs, area.Abs), max(standInAreaRel, area.Rel)) && rec.BBox.Contains(f.Centroid, position)
	}
	return geom.Within(f.Area, rec.Area, area.Abs, area.Rel) &&
		rec.Surface.Geom().SameShape(built, position) &&
		rec.BBox.Contains(f.Centroid, position)
}

// MatchFaces pairs every recorded face with its built faces, one recorded face to a disjoint set of built faces.
// Usually the set is one face. SolidCraft splits some faces that Fusion keeps whole (a cone cut apart by slots), so
// when no single face fits, the same-surface built faces inside the recorded box match as a group if their areas add up to the recorded area.
// It returns the built face indexes for each recorded face, in order.
func MatchFaces(recorded []timeline.FaceRecord, built []sc.Face) ([][]int, error) {
	return MatchFacesWithin(recorded, built, geom.AreaLimit{Abs: faceAreaAbs, Rel: faceAreaRel}, faceSurfTol)
}

// MatchFacesWithin is MatchFaces with the given limits on the area of each face and, in mm, on its position.
func MatchFacesWithin(recorded []timeline.FaceRecord, built []sc.Face, area geom.AreaLimit, position float64) ([][]int, error) {
	options := make([][][]int, len(recorded))
	for i, rec := range recorded {
		for _, f := range built {
			if faceFits(rec, f, area, position) {
				options[i] = append(options[i], []int{f.Index})
			}
		}
		if len(options[i]) == 0 {
			if group := faceGroup(rec, built, area, position); group != nil {
				options[i] = [][]int{group}
			}
		}
		if len(options[i]) == 0 {
			return nil, noFace(rec, built)
		}
	}
	return assign(recorded, options)
}

func faceGroup(rec timeline.FaceRecord, built []sc.Face, area geom.AreaLimit, position float64) []int {
	kind := string(rec.Surface.Geom().Kind)
	var group []int
	total := 0.0
	for _, f := range built {
		if f.SurfaceType == kind && rec.BBox.Contains(f.Centroid, position) &&
			rec.Surface.Geom().SameShape(BuiltSurface(f), position) {
			group = append(group, f.Index)
			total += f.Area
		}
	}
	if len(group) > 1 && geom.Within(total, rec.Area, max(standInAreaAbs, area.Abs), max(standInAreaRel, area.Rel)) {
		return group
	}
	return nil
}

func assign(recorded []timeline.FaceRecord, options [][][]int) ([][]int, error) {
	order := make([]int, len(recorded))
	for i := range order {
		order[i] = i
	}
	sort.SliceStable(order, func(a, b int) bool { return len(options[order[a]]) < len(options[order[b]]) })
	picks := make([][]int, len(recorded))
	taken := make(map[int]bool)
	for _, i := range order {
		var free [][]int
		for _, opt := range options[i] {
			if !anyTaken(opt, taken) {
				free = append(free, opt)
			}
		}
		switch len(free) {
		case 0:
			return nil, &NoMatchError{Kind: "face", Recorded: describeFace(recorded[i]), Nearest: "every fitting built face is taken by another recorded face"}
		case 1:
			picks[i] = free[0]
			for _, idx := range free[0] {
				taken[idx] = true
			}
		default:
			return nil, &AmbiguityError{Kind: "face", Recorded: describeFace(recorded[i]), Candidates: optionNames(free)}
		}
	}
	return picks, nil
}

func anyTaken(option []int, taken map[int]bool) bool {
	for _, idx := range option {
		if taken[idx] {
			return true
		}
	}
	return false
}

func optionNames(options [][]int) []string {
	out := make([]string, len(options))
	for i, o := range options {
		out[i] = fmt.Sprintf("faces %v", o)
	}
	return out
}

func noFace(rec timeline.FaceRecord, built []sc.Face) error {
	var nearest string
	best := math.Inf(1)
	for _, f := range built {
		if f.SurfaceType != string(rec.Surface.Geom().Kind) {
			continue
		}
		if d := math.Abs(f.Area - rec.Area); d < best {
			best, nearest = d, fmt.Sprintf("%s (area %.6f, centroid %v)", f.Name, f.Area, f.Centroid)
		}
	}
	return &NoMatchError{Kind: "face", Recorded: describeFace(rec), Nearest: nearest, Distance: best}
}

func describeFace(rec timeline.FaceRecord) string {
	return fmt.Sprintf("%s face of %s (area %.6f, box %v)", rec.Surface.Type, rec.Body, rec.Area, rec.BBox)
}

// MatchPlaneFace finds the one planar built face with the recorded area, normal and plane that contains the recorded point.
func MatchPlaneFace(point, normal geom.Vec3, area float64, built []sc.Face) (sc.Face, error) {
	var hits []sc.Face
	for _, f := range built {
		if f.SurfaceType != string(geom.Plane) || !geom.Within(f.Area, area, faceAreaAbs, faceAreaRel) {
			continue
		}
		plane := geom.Surface{Kind: geom.Plane, Origin: point, Axis: normal}
		if plane.SameShape(geom.Surface{Kind: geom.Plane, Origin: f.Point, Axis: f.PlaneNormal}, faceSurfTol) {
			hits = append(hits, f)
		}
	}
	desc := fmt.Sprintf("planar face (area %.6f, point %v, normal %v)", area, point, normal)
	switch len(hits) {
	case 0:
		return sc.Face{}, &NoMatchError{Kind: "face", Recorded: desc}
	case 1:
		return hits[0], nil
	default:
		if f, ok := nearestByCentroid(point, area, hits); ok {
			return f, nil
		}
		names := make([]string, len(hits))
		for i, f := range hits {
			names[i] = f.Name
		}
		return sc.Face{}, &AmbiguityError{Kind: "face", Recorded: desc, Candidates: names}
	}
}

// MatchPlaneFaces is MatchPlaneFace, or every face of the plane when SolidCraft keeps the recorded face in pieces.
func MatchPlaneFaces(point, normal geom.Vec3, area float64, built []sc.Face) ([]sc.Face, error) {
	face, err := MatchPlaneFace(point, normal, area, built)
	if err == nil {
		return []sc.Face{face}, nil
	}
	plane := geom.Surface{Kind: geom.Plane, Origin: point, Axis: normal}
	var pieces []sc.Face
	total := 0.0
	for _, f := range built {
		if f.SurfaceType == string(geom.Plane) && f.PlaneNormal.Dist(normal) <= faceSurfTol &&
			plane.SameShape(geom.Surface{Kind: geom.Plane, Origin: f.Point, Axis: f.PlaneNormal}, faceSurfTol) {
			pieces = append(pieces, f)
			total += f.Area
		}
	}
	if len(pieces) > 1 && geom.Within(total, area, standInAreaAbs, standInAreaRel) {
		return pieces, nil
	}
	return nil, err
}

// nearestByCentroid separates faces of one plane and one area, such as mirrored faces: the recorded point lies on the face,
// so its centroid is within about the face's size of it, and the next face is at least twice as far.
func nearestByCentroid(point geom.Vec3, area float64, hits []sc.Face) (sc.Face, bool) {
	sorted := slices.Clone(hits)
	slices.SortFunc(sorted, func(a, b sc.Face) int { return cmp.Compare(a.Centroid.Dist(point), b.Centroid.Dist(point)) })
	best, next := sorted[0].Centroid.Dist(point), sorted[1].Centroid.Dist(point)
	if best <= 2*math.Sqrt(area) && next >= 2*best {
		return sorted[0], true
	}
	return sc.Face{}, false
}
