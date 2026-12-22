package translate

import (
	"fmt"
	"math"
	"strings"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
)

// SketchPlan builds a sketch in phases. Some curves SolidCraft makes itself (projections, offsets, patterns); their ids are
// only known after the command ran, so the runner draws the plain curves, runs each generator, matches what it made to the
// recorded curves by geometry, and only then writes the constraints and dimensions with the ids it found.
type SketchPlan struct {
	Rec        timeline.SketchRecord
	Create     sc.Command
	Before     []sc.Command
	Plain      []sc.Command
	Generators []Generator
	// Curves and Points map a Fusion token to a SolidCraft id for what the plain commands drew.
	Curves map[string]string
	Points map[string]string
	// PlainSplines are plain splines and conics: their points get ids from SolidCraft, read back after drawing.
	PlainSplines []MappedCurve
	build        *sketchBuild
}

// Generator is one SolidCraft command that makes curves Fusion recorded as separate curves.
type Generator struct {
	Name string
	// Needs are the tokens that must have an id before the command can be written.
	Needs []string
	// Makes are the recorded curve tokens the command must reproduce.
	Makes []string
	// Variants returns the commands to try in order; the first that reproduces the recorded curves is kept.
	Variants func(curves map[string]string) []sc.Command
	Drawn    *Drawn
}

// Relations writes the free points, the fixes, the constraints and the dimensions with the ids found while building.
func (p *SketchPlan) Relations(curves, points map[string]string, pointAt map[string]geom.Vec2) (cmds []sc.Command, made, skipped string) {
	b := p.build
	for t, id := range curves {
		b.curveID[t] = id
	}
	for t, id := range points {
		b.pointID[t] = id
	}
	for id, at := range pointAt {
		b.pointAt[id] = at
	}
	b.freePointCmds, b.relationCmds, b.madeConstraints, b.madeDimensions, b.fixedCurves, b.fixedPoints = nil, nil, 0, 0, 0, 0
	b.skipped = map[string]int{}
	for k, v := range b.preSkipped {
		b.skipped[k] = v
	}
	b.relations(p.Rec)
	cmds = append(cmds, optional(b.freePointCmds)...)
	cmds = append(cmds, optional(b.relationCmds)...)
	return cmds, fmt.Sprintf("%d constraints, %d dimensions, %d curves and %d points fixed", b.madeConstraints, b.madeDimensions, b.fixedCurves, b.fixedPoints) + b.inferredNote(), b.skippedNote()
}

func exprText(e *timeline.Expr) string {
	if e == nil {
		return ""
	}
	return e.Expression
}

// unsigned drops a leading minus: SolidCraft takes the side from a point, not from the sign.
func unsigned(expression string) string {
	return strings.TrimPrefix(strings.TrimSpace(expression), "-")
}

func (b *sketchBuild) curveByToken(rec timeline.SketchRecord, token string) (timeline.Curve, bool) {
	for _, c := range rec.Curves {
		if c.Token == token {
			return c, true
		}
	}
	return timeline.Curve{}, false
}

// onCurve returns a point that lies on the recorded curve.
func onCurve(c timeline.Curve) []float64 {
	switch {
	case c.Type == "circle" && c.Center != nil:
		return []float64{c.Center[0] + c.Radius, c.Center[1]}
	case c.Start != nil && c.End != nil && c.Type == "line":
		return []float64{(c.Start[0] + c.End[0]) / 2, (c.Start[1] + c.End[1]) / 2}
	case c.Start != nil:
		return c.Start[:]
	case c.Nurbs != nil && len(c.Nurbs.ControlPoints) > 0:
		p := c.Nurbs.ControlPoints[0]
		return []float64{p[0], p[1]}
	}
	return nil
}

func tokensIn(ids map[string]string, tokens []string) bool {
	for _, t := range tokens {
		if _, ok := ids[t]; !ok {
			return false
		}
	}
	return true
}

func idsOf(curves map[string]string, tokens []string) []string {
	out := make([]string, len(tokens))
	for i, t := range tokens {
		out[i] = curves[t]
	}
	return out
}

// generators lists the SolidCraft commands that stand in for Fusion's projections, offsets and patterns.
func (b *sketchBuild) generators(rec timeline.SketchRecord) []Generator {
	var gens []Generator
	gens = append(gens, b.projections(rec)...)
	for _, c := range rec.Constraints {
		switch c.Type {
		case "offset":
			if g, ok := b.offsetGenerator(rec, c); ok {
				gens = append(gens, g)
			}
		case "circularpattern":
			if g, ok := b.circularGenerator(rec, c); ok {
				gens = append(gens, g)
			}
		case "rectangularpattern":
			if g, ok := b.rectangularGenerator(rec, c); ok {
				gens = append(gens, g)
			}
		}
	}
	return gens
}

// projections groups the reference curves by the model face or edge they were projected from.
func (b *sketchBuild) projections(rec timeline.SketchRecord) []Generator {
	type key struct {
		kind, body string
		point      geom.Vec3
	}
	groups := map[key][]string{}
	var order []key
	for _, c := range rec.Curves {
		src, ok := rec.Sources[c.Token]
		if !c.Reference || !ok || src.Point == nil || src.Body == "" || (src.Kind != "BRepFace" && src.Kind != "BRepEdge") {
			continue
		}
		k := key{src.Kind, src.Body, *src.Point}
		if _, seen := groups[k]; !seen {
			order = append(order, k)
		}
		groups[k] = append(groups[k], c.Token)
	}
	var gens []Generator
	for _, k := range order {
		k := k
		ref := map[string]any{"body": k.body}
		if k.kind == "BRepFace" {
			ref["face"] = k.point[:]
		} else {
			ref["edge"] = k.point[:]
		}
		command := cmd("sketch.project", map[string]any{"refs": []map[string]any{ref}, "projection_link": true, "construction": false})
		gens = append(gens, Generator{Name: fmt.Sprintf("projection of %s of %s", strings.ToLower(strings.TrimPrefix(k.kind, "BRep")), k.body), Makes: groups[k],
			Variants: func(map[string]string) []sc.Command { return []sc.Command{command} }})
		for _, t := range groups[k] {
			b.generated[t] = true
		}
	}
	return gens
}

func (b *sketchBuild) offsetGenerator(rec timeline.SketchRecord, c timeline.Constraint) (Generator, bool) {
	if len(c.Parents) == 0 || len(c.Children) == 0 || c.Distance == nil {
		return Generator{}, false
	}
	first, ok := b.curveByToken(rec, c.Children[0])
	side := onCurve(first)
	if !ok || side == nil {
		return Generator{}, false
	}
	for _, t := range c.Children {
		b.generated[t] = true
	}
	distance := unsigned(c.Distance.Expression)
	return Generator{Name: fmt.Sprintf("offset of %d curves", len(c.Parents)), Needs: c.Parents, Makes: c.Children,
		Variants: func(curves map[string]string) []sc.Command {
			var out []sc.Command
			for _, chain := range []bool{true, false} {
				out = append(out, cmd("sketch.offset", map[string]any{"curves": idsOf(curves, c.Parents), "distance": distance, "side": side, "chain": chain}))
			}
			return out
		}}, true
}

func (b *sketchBuild) circularGenerator(rec timeline.SketchRecord, c timeline.Constraint) (Generator, bool) {
	var centre []float64
	for _, p := range rec.Points {
		if p.Token == c.CenterPt && p.At != nil {
			centre = p.At[:]
		}
	}
	if len(c.Entities) == 0 || len(c.Created) == 0 || centre == nil || c.Quantity == nil {
		return Generator{}, false
	}
	for _, t := range c.Created {
		b.generated[t] = true
	}
	angle := "360 deg"
	if c.TotalAngle != nil {
		angle = c.TotalAngle.Expression
	}
	return Generator{Name: fmt.Sprintf("circular pattern of %d curves", len(c.Entities)), Needs: c.Entities, Makes: c.Created,
		Variants: func(curves map[string]string) []sc.Command {
			var out []sc.Command
			for _, reversed := range []bool{false, true} {
				out = append(out, cmd("sketch.pattern.circular", map[string]any{"entities": idsOf(curves, c.Entities), "center": centre, "count": c.Quantity.Expression, "angle": angle, "reversed": reversed}))
			}
			return out
		}}, true
}

func (b *sketchBuild) rectangularGenerator(rec timeline.SketchRecord, c timeline.Constraint) (Generator, bool) {
	if len(c.Entities) == 0 || len(c.Created) == 0 || c.QuantityOne == nil || c.DistanceOne == nil || c.DistanceType != 1 {
		return Generator{}, false
	}
	for _, t := range c.Created {
		b.generated[t] = true
	}
	return Generator{Name: fmt.Sprintf("rectangular pattern of %d curves", len(c.Entities)), Needs: c.Entities, Makes: c.Created,
		Variants: func(curves map[string]string) []sc.Command {
			var out []sc.Command
			for _, sign := range []float64{1, -1} {
				params := map[string]any{"entities": idsOf(curves, c.Entities), "count": c.QuantityOne.Expression, "spacing": signed(c.DistanceOne.Expression, sign)}
				if c.QuantityTwo != nil && c.QuantityTwo.Value > 1 && c.DistanceTwo != nil {
					params["count2"], params["spacing2"] = c.QuantityTwo.Expression, signed(c.DistanceTwo.Expression, sign)
				}
				out = append(out, cmd("sketch.pattern.rectangular", params))
			}
			return out
		}}, true
}

func signed(expression string, sign float64) string {
	if sign >= 0 || math.IsNaN(sign) {
		return expression
	}
	return "-(" + expression + ")"
}
