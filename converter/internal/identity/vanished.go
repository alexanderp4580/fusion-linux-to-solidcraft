package identity

import (
	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/timeline"
)

const vanishedSurfaceTol = 1e-6

// Vanished returns the faces of before that have no counterpart in after.
// A face survives when an after face has the same surface and a box that overlaps its box: healing grows the neighbours but keeps their surface.
// A wrong reading deletes too few or too many faces, and the gate then fails the step.
func Vanished(before, after []timeline.FaceRecord) []timeline.FaceRecord {
	var gone []timeline.FaceRecord
	for _, b := range before {
		surface := b.Surface.Geom()
		survives := false
		for _, a := range after {
			if surface.SameShape(a.Surface.Geom(), vanishedSurfaceTol) && b.BBox.Overlaps(a.BBox, vanishedSurfaceTol) && sameKind(surface, a) {
				survives = true
				break
			}
		}
		if !survives {
			gone = append(gone, b)
		}
	}
	return gone
}

func sameKind(surface geom.Surface, a timeline.FaceRecord) bool {
	return a.Surface.Geom().Kind == surface.Kind
}
