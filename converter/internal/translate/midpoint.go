package translate

import (
	"fmt"
	"math"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/timeline"
)

// Fusion can tie the midpoints of two lines, but its API returns only one of them.
// The other one is taken from the geometry, and only when a single line qualifies.
func (b *sketchBuild) lineMidpointPairs(rec timeline.SketchRecord) {
	named := map[string]bool{}
	for _, c := range rec.Constraints {
		if halfMidpoint(c) {
			named[c.Refs[0]] = true
		}
	}
	tied := map[string]bool{}
	for _, c := range rec.Constraints {
		if !halfMidpoint(c) {
			continue
		}
		if !b.tieMidpoint(rec, c.Refs[0], named, tied) {
			b.skipped[c.Type]++
			continue
		}
		b.madeConstraints++
	}
}

func halfMidpoint(c timeline.Constraint) bool {
	return c.Type == "midpoint" && len(c.Refs) == 1
}

func (b *sketchBuild) tieMidpoint(rec timeline.SketchRecord, token string, named, tied map[string]bool) bool {
	id, ok := b.curveID[token]
	mid, isLine := lineMiddle(rec, token)
	if !ok || !isLine {
		return false
	}
	hub, partner := b.pointAtPlace(mid), ""
	if hub == "" {
		partners := b.midpointPartners(rec, mid, named)
		if len(partners) != 1 {
			return false
		}
		hub, partner = b.addHub(mid), partners[0]
	}
	if !tied[token] {
		tied[token] = true
		b.midpoint(hub, id)
	}
	if partner != "" {
		b.midpoint(hub, partner)
		b.inferred++
	}
	return true
}

func (b *sketchBuild) inferredNote() string {
	if b.inferred == 0 {
		return ""
	}
	return fmt.Sprintf(", %d midpoint partners read from geometry", b.inferred)
}

func (b *sketchBuild) midpointPartners(rec timeline.SketchRecord, mid geom.Vec2, named map[string]bool) []string {
	var ids []string
	for _, c := range rec.Curves {
		other, isLine := lineMiddle(rec, c.Token)
		if id, drawn := b.curveID[c.Token]; drawn && isLine && !named[c.Token] && samePlace(mid, other) {
			ids = append(ids, id)
		}
	}
	return ids
}

func (b *sketchBuild) addHub(at geom.Vec2) string {
	b.hubs++
	id := fmt.Sprintf("mp%d", b.hubs)
	b.pointAt[id] = at
	b.freePointCmds = append(b.freePointCmds, cmd("sketch.point", map[string]any{"point": at[:], "id": id}))
	return id
}

func (b *sketchBuild) midpoint(point, line string) {
	b.relationCmds = append(b.relationCmds, cmd("sketch.constraint.midpoint", map[string]any{"point": point, "line": line}))
}

func lineMiddle(rec timeline.SketchRecord, token string) (geom.Vec2, bool) {
	for _, c := range rec.Curves {
		if token != "" && c.Token == token && c.Type == "line" && c.Start != nil && c.End != nil {
			return geom.Vec2{(c.Start[0] + c.End[0]) / 2, (c.Start[1] + c.End[1]) / 2}, true
		}
	}
	return geom.Vec2{}, false
}

func samePlace(a, b geom.Vec2) bool {
	return math.Hypot(a[0]-b[0], a[1]-b[1]) < pointTol
}
