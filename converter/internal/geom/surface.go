package geom

import "math"

type SurfaceKind string

const (
	Plane    SurfaceKind = "plane"
	Cylinder SurfaceKind = "cylinder"
	Cone     SurfaceKind = "cone"
	Sphere   SurfaceKind = "sphere"
	Torus    SurfaceKind = "torus"
	Spline   SurfaceKind = "spline"
)

// Surface describes the analytic shape of a face. Unused fields stay zero.
// A cone is compared by its Apex, Axis and HalfAngle.
type Surface struct {
	Kind      SurfaceKind
	Origin    Vec3
	Apex      Vec3
	ApexAlt   Vec3
	HasAlt    bool
	Axis      Vec3
	Radius    float64
	HalfAngle float64
}

// SameShape reports whether the receiver (recorded) and o (built) are the same analytic surface within tol.
// A plane may point either way. Spline, sphere and torus match by kind only: their shape is compared by area and box.
func (s Surface) SameShape(o Surface, tol float64) bool {
	if s.Kind != o.Kind {
		return false
	}
	switch s.Kind {
	case Plane:
		return parallel(s.Axis, o.Axis, tol) && math.Abs(s.Axis.Unit().Dot(o.Origin.Sub(s.Origin))) <= tol
	case Cylinder:
		return math.Abs(s.Radius-o.Radius) <= tol && parallel(s.Axis, o.Axis, tol) && s.distanceToAxis(o.Origin) <= tol
	case Cone:
		return s.sameCone(o, tol)
	default:
		return true
	}
}

func (s Surface) distanceToAxis(p Vec3) float64 {
	axis := s.Axis.Unit()
	offset := p.Sub(s.Origin)
	along := axis.Dot(offset)
	return offset.Sub(Vec3{axis[0] * along, axis[1] * along, axis[2] * along}).Len()
}

func (s Surface) sameCone(o Surface, tol float64) bool {
	if math.Abs(s.HalfAngle-o.HalfAngle) > tol || !parallel(s.Axis, o.Axis, tol) {
		return false
	}
	for _, a := range s.apexes() {
		for _, b := range o.apexes() {
			if a.Dist(b) <= tol {
				return true
			}
		}
	}
	return false
}

func (s Surface) apexes() []Vec3 {
	if s.HasAlt {
		return []Vec3{s.Apex, s.ApexAlt}
	}
	return []Vec3{s.Apex}
}

// ConeApexes returns the two places the apex can be: Fusion's cone axis points toward the apex in some faces and away from it in others.
func ConeApexes(origin, axis Vec3, radius, halfAngle float64) (Vec3, Vec3) {
	reach := radius / math.Tan(halfAngle)
	unit := axis.Unit()
	toward := Vec3{origin[0] + reach*unit[0], origin[1] + reach*unit[1], origin[2] + reach*unit[2]}
	away := Vec3{origin[0] - reach*unit[0], origin[1] - reach*unit[1], origin[2] - reach*unit[2]}
	return toward, away
}

func parallel(a, b Vec3, tol float64) bool {
	return a.Unit().Cross(b.Unit()).Len() <= tol
}
