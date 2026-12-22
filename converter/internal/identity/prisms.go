package identity

import (
	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/timeline"
)

// Fusion's box of a spline profile is loose by some tenths of a millimetre, while its area is exact.
const (
	prismBoxTol    = 1.0
	prismVolumeRel = 1e-6
)

// Prism is the solid one profile sweeps: its box in model space and its volume.
type Prism struct {
	Box    geom.BBox
	Volume float64
}

// GroupPrisms returns, for each body, the prisms that together have its box and volume. Every prism belongs to one body.
func GroupPrisms(prisms []Prism, bodies []timeline.Body) ([][]int, bool) {
	groups := make([][]int, len(bodies))
	var place func(i int) bool
	place = func(i int) bool {
		if i == len(prisms) {
			return explains(prisms, groups, bodies)
		}
		for b, body := range bodies {
			if !body.BBox.Contains(prisms[i].Box[0], prismBoxTol) || !body.BBox.Contains(prisms[i].Box[1], prismBoxTol) {
				continue
			}
			groups[b] = append(groups[b], i)
			if place(i + 1) {
				return true
			}
			groups[b] = groups[b][:len(groups[b])-1]
		}
		return false
	}
	return groups, place(0)
}

func explains(prisms []Prism, groups [][]int, bodies []timeline.Body) bool {
	for b, group := range groups {
		if len(group) == 0 {
			return false
		}
		box, volume := prisms[group[0]].Box, 0.0
		for _, i := range group {
			box = Union(box, prisms[i].Box)
			volume += prisms[i].Volume
		}
		if box.MaxDiff(bodies[b].BBox) > prismBoxTol || !geom.Within(volume, bodies[b].Volume, 0, prismVolumeRel) {
			return false
		}
	}
	return true
}

func Union(a, b geom.BBox) geom.BBox {
	for i := range 3 {
		a[0][i] = min(a[0][i], b[0][i])
		a[1][i] = max(a[1][i], b[1][i])
	}
	return a
}
