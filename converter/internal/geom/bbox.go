package geom

type BBox [2]Vec3

func (b BBox) Contains(p Vec3, margin float64) bool {
	for i := 0; i < 3; i++ {
		if p[i] < b[0][i]-margin || p[i] > b[1][i]+margin {
			return false
		}
	}
	return true
}

// MaxDiff is the largest absolute difference of one corner coordinate.
func (b BBox) MaxDiff(o BBox) float64 {
	return max(b[0].MaxDiff(o[0]), b[1].MaxDiff(o[1]))
}

func (b BBox) Center() Vec3 {
	return Vec3{(b[0][0] + b[1][0]) / 2, (b[0][1] + b[1][1]) / 2, (b[0][2] + b[1][2]) / 2}
}

// Overlaps reports whether the boxes share at least a point, within margin.
func (b BBox) Overlaps(o BBox, margin float64) bool {
	for i := 0; i < 3; i++ {
		if b[1][i]+margin < o[0][i] || o[1][i]+margin < b[0][i] {
			return false
		}
	}
	return true
}
