package translate

import (
	"fmt"
	"math"
	"slices"
	"sort"
	"strings"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
)

const pointTol = 1e-6

// sketchBuild collects the commands for one recorded sketch. SolidCraft ids are predictable: curves with an id parameter get f<i>,
// control-point splines get s<n> and conics n<n> in creation order.
type sketchBuild struct {
	curveCmds       []sc.Command
	freePointCmds   []sc.Command
	relationCmds    []sc.Command
	curveID         map[string]string
	pointID         map[string]string
	pointAt         map[string]geom.Vec2
	splines, conics int
	madeConstraints int
	madeDimensions  int
	fixedCurves     int
	fixedPoints     int
	hubs            int
	inferred        int
	skipped         map[string]int
	// generated holds the tokens of curves SolidCraft makes itself in a dynamic plan; preSkipped the notes made while planning it.
	generated  map[string]bool
	preSkipped map[string]int
	// handledByGenerator turns the generating constraint and offset dimension types into silence: the generator command makes them.
	handledByGenerator bool
	// plainSplines are the plain curves whose point ids SolidCraft names itself, found after drawing.
	plainSplines []MappedCurve
}

// MappedCurve is a recorded curve drawn plain whose points the runner must read back to give them ids.
type MappedCurve struct {
	Curve timeline.Curve
	ID    string
}

func newSketchBuild(rec timeline.SketchRecord) *sketchBuild {
	return &sketchBuild{curveID: map[string]string{}, pointID: map[string]string{}, pointAt: map[string]geom.Vec2{}, skipped: map[string]int{}, generated: map[string]bool{}, preSkipped: map[string]int{}}
}

func optional(cmds []sc.Command) []sc.Command {
	out := make([]sc.Command, len(cmds))
	for i, c := range cmds {
		c.Optional = true
		out[i] = c
	}
	return out
}

func (b *sketchBuild) commands(rec timeline.SketchRecord, withRelations bool) []sc.Command {
	cmds := []sc.Command{cmd("sketch.create", map[string]any{"plane": planeParam(rec), "name": rec.Name})}
	cmds = append(cmds, b.curveCmds...)
	if withRelations {
		cmds = append(cmds, optional(b.freePointCmds)...)
		cmds = append(cmds, optional(b.relationCmds)...)
	}
	return append(cmds, cmd("sketch.finish", map[string]any{}))
}

func (b *sketchBuild) skippedNote() string {
	if len(b.skipped) == 0 {
		return ""
	}
	var parts []string
	for k, n := range b.skipped {
		parts = append(parts, fmt.Sprintf("%d %s", n, k))
	}
	sort.Strings(parts)
	return "; not converted: " + strings.Join(parts, ", ")
}

func (b *sketchBuild) curve(s timeline.Step, i int, c timeline.Curve) error {
	if b.generated[c.Token] {
		return nil
	}
	if c.ZeroLength() {
		b.skipped["zero-length line"]++
		return nil
	}
	switch c.Type {
	case "line", "circle", "arc":
		command, err := curveCommand(s, i, c)
		if err != nil {
			return err
		}
		b.curveCmds = append(b.curveCmds, command)
		id := CurveID(i)
		b.noteCurve(c, id)
		for role, token := range c.PointTokens {
			var at *geom.Vec2
			switch role {
			case "start":
				at = c.Start
			case "end":
				at = c.End
			case "center":
				at = c.Center
			}
			if token != "" && at != nil {
				b.pointID[token] = id + "." + role
				b.pointAt[id+"."+role] = *at
			}
		}
		return nil
	case "fixed_spline", "control_spline", "fitted_spline":
		command, err := splineCommand(s, i, c)
		if err != nil {
			return err
		}
		b.splines++
		b.curveCmds = append(b.curveCmds, command)
		id := fmt.Sprintf("s%d", b.splines)
		b.noteCurve(c, id)
		b.plainSplines = append(b.plainSplines, MappedCurve{c, id})
		return nil
	case "conic":
		command, err := conicCommand(s, i, c)
		if err != nil {
			return err
		}
		b.conics++
		b.curveCmds = append(b.curveCmds, command)
		id := fmt.Sprintf("n%d", b.conics)
		b.noteCurve(c, id)
		b.plainSplines = append(b.plainSplines, MappedCurve{c, id})
		return nil
	}
	return unsupported(s, fmt.Sprintf("sketch curve %d has type %q", i, c.Type))
}

func (b *sketchBuild) noteCurve(c timeline.Curve, id string) {
	if c.Token != "" {
		b.curveID[c.Token] = id
	}
}

// ref resolves a Fusion token to a SolidCraft curve or point id.
func (b *sketchBuild) ref(token string) (string, bool) {
	if id, ok := b.curveID[token]; ok {
		return id, true
	}
	id, ok := b.pointID[token]
	return id, ok
}

func (b *sketchBuild) isCurve(id string) bool {
	for _, c := range b.curveID {
		if c == id {
			return true
		}
	}
	return false
}

func (b *sketchBuild) relations(rec timeline.SketchRecord) {
	b.freePoints(rec)
	b.fixLocked(rec)
	b.lineMidpointPairs(rec)
	b.joinToUnmerged(rec)
	for _, c := range rec.Constraints {
		if halfMidpoint(c) || (b.handledByGenerator && generating(c.Type)) {
			continue
		}
		if b.merged(c) {
			b.skipped["coincident held by a shared point"]++
			continue
		}
		if command, ok := b.constraint(c); ok {
			b.relationCmds = append(b.relationCmds, command)
			b.madeConstraints++
		} else {
			b.skipped[c.Type]++
		}
	}
	for _, d := range rec.Dimensions {
		if b.handledByGenerator && d.Type == "offsetcurves" {
			continue
		}
		if command, ok := b.dimension(d); ok {
			b.relationCmds = append(b.relationCmds, command)
			b.madeDimensions++
		} else {
			b.skipped["dimension "+d.Type]++
		}
	}
}

// freePoints draws the sketch points that are not the end of a curve, at the place Fusion records.
func (b *sketchBuild) freePoints(rec timeline.SketchRecord) {
	n := 0
	for _, p := range rec.Points {
		if p.Token == "" || p.At == nil {
			continue
		}
		if _, ok := b.pointID[p.Token]; ok {
			continue
		}
		if _, ok := b.curveID[p.Token]; ok {
			continue
		}
		if p.Fixed && samePlace(*p.At, geom.Vec2{}) {
			b.pointID[p.Token] = "origin"
			b.pointAt["origin"] = *p.At
			continue
		}
		if same := b.pointAtPlace(*p.At); same != "" {
			b.pointID[p.Token] = same
			continue
		}
		n++
		id := fmt.Sprintf("fp%d", n)
		b.pointID[p.Token] = id
		b.pointAt[id] = *p.At
		b.freePointCmds = append(b.freePointCmds, cmd("sketch.point", map[string]any{"point": p.At[:], "id": id}))
	}
}

func (b *sketchBuild) pointAtPlace(at geom.Vec2) string {
	best := ""
	for id, other := range b.pointAt {
		if samePlace(other, at) && (best == "" || id < best) {
			best = id
		}
	}
	return best
}

func (b *sketchBuild) constraint(c timeline.Constraint) (sc.Command, bool) {
	refs := make([]string, len(c.Refs))
	for i, t := range c.Refs {
		id, ok := b.ref(t)
		if !ok {
			return sc.Command{}, false
		}
		refs[i] = id
	}
	switch {
	case (c.Type == "horizontal" || c.Type == "vertical") && len(refs) == 1:
		return cmd("sketch.constraint."+c.Type, map[string]any{"line": refs[0]}), true
	case c.Type == "coincident" && len(refs) == 2 && refs[0] != refs[1]:
		return cmd("sketch.constraint.coincident", map[string]any{"a": refs[0], "b": refs[1]}), true
	case c.Type == "midpoint" && len(refs) == 2 && b.isCurve(refs[0]) != b.isCurve(refs[1]):
		point, line := refs[0], refs[1]
		if b.isCurve(refs[0]) {
			point, line = refs[1], refs[0]
		}
		return cmd("sketch.constraint.midpoint", map[string]any{"point": point, "line": line}), true
	case len(refs) == 2 && slicesContains([]string{"parallel", "perpendicular", "concentric", "equal", "tangent", "collinear"}, c.Type):
		return cmd("sketch.constraint."+c.Type, map[string]any{"a": refs[0], "b": refs[1]}), true
	case c.Type == "symmetry" && len(refs) == 3:
		return cmd("sketch.constraint.symmetry", map[string]any{"a": refs[0], "b": refs[1], "line": refs[2]}), true
	}
	return sc.Command{}, false
}

func slicesContains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

func (b *sketchBuild) dimension(d timeline.Dimension) (sc.Command, bool) {
	refs := make([]string, len(d.Refs))
	for i, t := range d.Refs {
		id, ok := b.ref(t)
		if !ok {
			return sc.Command{}, false
		}
		refs[i] = id
	}
	if len(refs) == 0 || d.Expression == "" {
		return sc.Command{}, false
	}
	params := map[string]any{"entities": refs, "value": d.Expression}
	switch {
	case d.Type == "linear" && len(refs) == 2:
		params["type"] = b.linearKind(refs, d.ValueMM)
	case d.Type == "offset" && len(refs) == 2:
		params["type"] = "distance"
	case d.Type == "angular" && len(refs) == 2:
		params["type"] = "angle"
	case d.Type == "diameter" && len(refs) == 1:
		params["type"] = "diameter"
	case d.Type == "radial" && len(refs) == 1:
		params["type"] = "radius"
	default:
		return sc.Command{}, false
	}
	command := cmd("sketch.dimension", params)
	command.Retry = []map[string]any{{"driven": true}}
	if d.Type != "angular" {
		literal := fmt.Sprintf("%.9g mm", d.ValueMM)
		command.Retry = append(command.Retry, map[string]any{"value": literal}, map[string]any{"value": literal, "driven": true})
	}
	return command, true
}

// linearKind tells a horizontal, vertical or free distance from where the two points lie.
func (b *sketchBuild) linearKind(refs []string, value float64) string {
	a, aok := b.pointAt[refs[0]]
	c, cok := b.pointAt[refs[1]]
	if !aok || !cok {
		return "distance"
	}
	dx, dy := math.Abs(a[0]-c[0]), math.Abs(a[1]-c[1])
	const tol = 1e-6
	switch {
	case math.Abs(dx-value) < tol && (dy < tol || math.Abs(dy-value) >= tol):
		return "horizontal"
	case math.Abs(dy-value) < tol && (dx < tol || math.Abs(dx-value) >= tol):
		return "vertical"
	}
	return "distance"
}

// CurveIDs lists the SolidCraft id of every recorded curve, in order: f<i> for lines, circles and arcs, s<n> for splines, n<n> for conics.
func CurveIDs(rec timeline.SketchRecord) []string {
	ids := make([]string, len(rec.Curves))
	splines, conics := 0, 0
	for i, c := range rec.Curves {
		switch c.Type {
		case "fixed_spline", "control_spline", "fitted_spline":
			splines++
			ids[i] = fmt.Sprintf("s%d", splines)
		case "conic":
			conics++
			ids[i] = fmt.Sprintf("n%d", conics)
		default:
			ids[i] = CurveID(i)
			if c.ZeroLength() {
				ids[i] = ""
			}
		}
	}
	return ids
}

// fixLocked fixes what cannot move in Fusion: projected geometry and geometry locked by hand.
// SolidCraft draws projections as plain curves, so the fix keeps them where Fusion has them.
func (b *sketchBuild) fixLocked(rec timeline.SketchRecord) {
	curves := b.lockedCurves(rec)
	points := b.lockedPoints(rec, curves)
	for _, ids := range [][]string{curves, points} {
		if len(ids) > 0 {
			b.relationCmds = append(b.relationCmds, cmd("sketch.constraint.fix", map[string]any{"entities": ids, "fixed": true}))
		}
	}
	b.fixedCurves, b.fixedPoints = len(curves), len(points)
}

func (b *sketchBuild) lockedCurves(rec timeline.SketchRecord) []string {
	var ids []string
	for i, id := range CurveIDs(rec) {
		c := rec.Curves[i]
		if b.generated[c.Token] {
			id = b.curveID[c.Token]
		}
		if (c.Reference || c.Fixed || c.Linked || (rec.FullyConstrained && freeFormed(c.Type))) && id != "" {
			ids = append(ids, id)
		}
	}
	return ids
}

// lockedPoints leaves out the points of locked curves, which the curve fix already holds.
func (b *sketchBuild) lockedPoints(rec timeline.SketchRecord, lockedCurves []string) []string {
	var ids []string
	for _, p := range rec.Points {
		id := b.pointID[p.Token]
		owner, _, _ := strings.Cut(id, ".")
		if (p.Fixed || p.Linked) && id != "" && id != "origin" && !slices.Contains(lockedCurves, owner) && !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	return ids
}

// merged reports a coincident constraint between two points that SolidCraft already draws as one point.
func (b *sketchBuild) merged(c timeline.Constraint) bool {
	if c.Type != "coincident" || len(c.Refs) != 2 {
		return false
	}
	first, ok1 := b.ref(c.Refs[0])
	second, ok2 := b.ref(c.Refs[1])
	return ok1 && ok2 && first == second
}

func generating(kind string) bool {
	return kind == "offset" || kind == "circularpattern" || kind == "rectangularpattern"
}

// freeFormed curves are drawn from control points that carry none of Fusion's constraints.
func freeFormed(kind string) bool {
	return kind == "conic" || strings.HasSuffix(kind, "_spline")
}
