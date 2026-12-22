package timeline

import (
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"fusionexport/converter/internal/geom"
)

type Operation string

const (
	OpJoin   Operation = "0"
	OpCut    Operation = "1"
	OpCommon Operation = "2"
	OpNew    Operation = "3"
)

type ProfileRecord struct {
	Sketch   string    `json:"sketch"`
	Point    geom.Vec3 `json:"point"`
	Centroid geom.Vec3 `json:"centroid_model"`
	Area     float64   `json:"area_mm2"`
	BBox     geom.BBox `json:"bbox_model"`
}

type ProfileFace struct {
	Point  geom.Vec3 `json:"point"`
	Body   string    `json:"body"`
	Area   float64   `json:"area_mm2"`
	Normal geom.Vec3 `json:"normal"`
}

// SketchCentroid is the recorded centroid in sketch coordinates. The extractor names the field centroid_model but writes sketch x and y.
func (p ProfileRecord) SketchCentroid() geom.Vec2 { return geom.Vec2{p.Centroid[0], p.Centroid[1]} }

type Extrude struct {
	ProfileFaces     []ProfileFace   `json:"profile_faces"`
	Operation        Operation       `json:"operation"`
	Distance         Quantity        `json:"distance"`
	Taper            Quantity        `json:"taper"`
	ExtentType       string          `json:"extent_type"`
	ExtentDefinition string          `json:"extent_definition"`
	StartDefinition  string          `json:"start_definition"`
	ProfileCount     int             `json:"profile_count"`
	Profiles         []ProfileRecord `json:"profiles"`
	X                struct {
		Props struct {
			ExtentOne struct {
				IsFullLength bool `json:"isFullLength"`
			} `json:"extentOne"`
			Profile json.RawMessage `json:"profile"`
		} `json:"props"`
	} `json:"x"`
}

// OtherProfileFace is the plane face the feature itself names when it is none of the recorded profile faces.
func (e Extrude) OtherProfileFace() (ProfileFace, bool) {
	var p struct {
		Kind string `json:"_"`
		Face struct {
			ProfileFace
			Surface struct {
				Type   string    `json:"type"`
				Normal geom.Vec3 `json:"normal"`
			} `json:"surface"`
		} `json:"face"`
	}
	if json.Unmarshal(e.X.Props.Profile, &p) != nil || p.Kind != "face" || p.Face.Surface.Type != "Plane" {
		return ProfileFace{}, false
	}
	other := p.Face.ProfileFace
	other.Normal = p.Face.Surface.Normal
	recorded := slices.ContainsFunc(e.ProfileFaces, func(f ProfileFace) bool { return f.Point.Sub(other.Point).Len() < 0.01 })
	return other, !recorded
}

func (e Extrude) Symmetric() bool {
	return e.ExtentType == "2" && e.ExtentDefinition == "SymmetricExtentDefinition"
}

// Convention says whether the symmetric distance is the whole length or the length of each side.
func (e Extrude) Convention() string {
	if e.X.Props.ExtentOne.IsFullLength {
		return "total_distance"
	}
	return "legacy_per_side"
}

func (s Step) Extrude() (Extrude, error) {
	var e Extrude
	if err := s.Decode(&e); err != nil {
		return e, err
	}
	if len(e.Profiles) == 0 && len(e.ProfileFaces) == 0 {
		return e, s.Missing("profiles", "no sketch profile and no profile face recorded")
	}
	if len(e.Profiles) > 0 && len(e.Profiles) != e.ProfileCount {
		return e, s.Missing("profiles", "profile_count differs from the recorded profiles")
	}
	if len(e.Profiles) == 0 && len(e.ProfileFaces) < e.ProfileCount {
		return e, s.Missing("profile_faces", "fewer recorded profile faces than the profile count")
	}
	return e, nil
}

type EdgeRecord struct {
	Point  geom.Vec3    `json:"point"`
	Length float64      `json:"length_mm"`
	Curve  string       `json:"curve"`
	Ends   [2]geom.Vec3 `json:"ends"`
	Body   string       `json:"body"`
}

type EdgeSet struct {
	Kind      string       `json:"kind"`
	Points    []geom.Vec3  `json:"edge_points"`
	Refs      []EdgeRecord `json:"edge_refs"`
	Distance  *Quantity    `json:"distance"`
	Distance2 *Quantity    `json:"distance2"`
	Radius    *Quantity    `json:"radius"`
	Angle     *Quantity    `json:"angle"`
}

type Fillet struct {
	EdgeSets []EdgeSet `json:"edge_sets"`
	X        struct {
		Props struct {
			IsTangentChain bool `json:"isTangentChain"`
		} `json:"props"`
	} `json:"x"`
}

func (f Fillet) TangentChain() bool { return f.X.Props.IsTangentChain }

func (s Step) Fillet() (Fillet, error) {
	var f Fillet
	if err := s.Decode(&f); err != nil {
		return f, err
	}
	if len(f.EdgeSets) == 0 {
		return f, s.Missing("edge_sets", "no edge set recorded")
	}
	return f, nil
}

type Chamfer struct {
	EdgeSets []EdgeSet `json:"edge_sets"`
	X        struct {
		Props struct {
			IsTangentChain bool `json:"isTangentChain"`
		} `json:"props"`
	} `json:"x"`
}

func (c Chamfer) TangentChain() bool { return c.X.Props.IsTangentChain }

func (s Step) Chamfer() (Chamfer, error) {
	var c Chamfer
	if err := s.Decode(&c); err != nil {
		return c, err
	}
	if len(c.EdgeSets) == 0 {
		return c, s.Missing("edge_sets", "no edge set recorded")
	}
	return c, nil
}

type OffsetFaces struct {
	Distance Quantity `json:"distance"`
	X        struct {
		Inputs struct {
			InputFaces struct {
				Items []struct {
					Face FaceRecord `json:"face"`
				} `json:"items"`
			} `json:"inputFaces"`
		} `json:"inputs"`
	} `json:"x"`
}

func (o OffsetFaces) Faces() []FaceRecord {
	out := make([]FaceRecord, 0, len(o.X.Inputs.InputFaces.Items))
	for _, it := range o.X.Inputs.InputFaces.Items {
		out = append(out, it.Face)
	}
	return out
}

func (s Step) OffsetFaces() (OffsetFaces, error) {
	var o OffsetFaces
	if err := s.Decode(&o); err != nil {
		return o, err
	}
	if len(o.Faces()) == 0 {
		return o, s.Missing("x.inputs.inputFaces.items", "no input face recorded")
	}
	return o, nil
}

type bodyHolder struct {
	Kind string `json:"_"`
	Body Body   `json:"body"`
}

type bodyList struct {
	Items []bodyHolder `json:"items"`
}

func (l bodyList) Names() []string {
	names := make([]string, 0, len(l.Items))
	for _, it := range l.Items {
		names = append(names, it.Body.Name)
	}
	return names
}

type Combine struct {
	Operation Operation `json:"operation"`
	KeepTools bool      `json:"keep_tools"`
	X         struct {
		Inputs struct {
			Target bodyHolder `json:"targetBody"`
			Tools  bodyList   `json:"toolBodies"`
		} `json:"inputs"`
	} `json:"x"`
}

func (c Combine) Target() string  { return c.X.Inputs.Target.Body.Name }
func (c Combine) Tools() []string { return c.X.Inputs.Tools.Names() }

func (s Step) Combine() (Combine, error) {
	var c Combine
	if err := s.Decode(&c); err != nil {
		return c, err
	}
	if c.Target() == "" || len(c.Tools()) == 0 {
		return c, s.Missing("x.inputs", "target or tool bodies missing")
	}
	return c, nil
}

type CopyPaste struct {
	X struct {
		Inputs struct {
			Source bodyList `json:"sourceBody"`
		} `json:"inputs"`
	} `json:"x"`
}

func (c CopyPaste) Sources() []string { return c.X.Inputs.Source.Names() }

func (s Step) CopyPaste() (CopyPaste, error) {
	var c CopyPaste
	if err := s.Decode(&c); err != nil {
		return c, err
	}
	if len(c.Sources()) == 0 {
		return c, s.Missing("x.inputs.sourceBody", "no source body recorded")
	}
	return c, nil
}

// FaceContext holds every solid body's faces just before and just after a step, keyed by "component/body".
type FaceContext struct {
	Before map[string][]FaceRecord `json:"before"`
	After  map[string][]FaceRecord `json:"after"`
}

type DeleteFace struct {
	Context *FaceContext `json:"delete_face_context"`
}

func (s Step) DeleteFace() (FaceContext, error) {
	var d DeleteFace
	if err := s.Decode(&d); err != nil {
		return FaceContext{}, err
	}
	if d.Context == nil || len(d.Context.Before) == 0 {
		return FaceContext{}, s.Missing("delete_face_context", "faces before and after the step are missing: extract the timeline again with the patched extractor")
	}
	return *d.Context, nil
}

type paramRef struct {
	Expression string `json:"expression"`
}

type sketchPointRef struct {
	World  geom.Vec3 `json:"world"`
	Sketch string    `json:"sketch"`
}

type Hole struct {
	axes     []geom.Vec3
	Distance Quantity `json:"distance"`
	X        struct {
		Props struct {
			HoleType            int       `json:"holeType"`
			HoleDiameter        paramRef  `json:"holeDiameter"`
			TipAngle            paramRef  `json:"tipAngle"`
			CountersinkDiameter *paramRef `json:"countersinkDiameter"`
			CountersinkAngle    *paramRef `json:"countersinkAngle"`
			CounterboreDiameter *paramRef `json:"counterboreDiameter"`
			CounterboreDepth    *paramRef `json:"counterboreDepth"`
			Position            *struct {
				MM geom.Vec3 `json:"mm"`
			} `json:"position"`
			Direction struct {
				V geom.Vec3 `json:"v"`
			} `json:"direction"`
			ExtentDefinition struct {
				Type string `json:"type"`
			} `json:"extentDefinition"`
		} `json:"props"`
		Inputs struct {
			Position struct {
				Type         string          `json:"type"`
				SketchPoint  *sketchPointRef `json:"sketchPoint"`
				SketchPoints *struct {
					Items []sketchPointRef `json:"items"`
				} `json:"sketchPoints"`
			} `json:"holePositionDefinition"`
		} `json:"inputs"`
	} `json:"x"`
}

func (h Hole) Type() int                   { return h.X.Props.HoleType }
func (h Hole) Diameter() string            { return h.X.Props.HoleDiameter.Expression }
func (h Hole) TipAngle() string            { return h.X.Props.TipAngle.Expression }
func (h Hole) Direction() geom.Vec3        { return h.X.Props.Direction.V }
func (h Hole) ExtentType() string          { return h.X.Props.ExtentDefinition.Type }
func (h Hole) CountersinkDiameter() string { return exprOf(h.X.Props.CountersinkDiameter) }
func (h Hole) CountersinkAngle() string    { return exprOf(h.X.Props.CountersinkAngle) }
func (h Hole) CounterboreDiameter() string { return exprOf(h.X.Props.CounterboreDiameter) }
func (h Hole) CounterboreDepth() string    { return exprOf(h.X.Props.CounterboreDepth) }

func exprOf(p *paramRef) string {
	if p == nil {
		return ""
	}
	return p.Expression
}

const axisTolerance = 1e-5

// axesOf finds where each hole axis of the recorded faces crosses the plane of the one position Fusion kept.
func (h Hole) axesOf(faces []FaceRecord) []geom.Vec3 {
	single := h.X.Props.Position
	if single == nil {
		return nil
	}
	along := h.X.Props.Direction.V
	var out []geom.Vec3
	for _, f := range faces {
		if f.Surface.Type != "Cylinder" {
			continue
		}
		offset := f.Surface.Origin.Sub(single.MM)
		depth := offset[0]*along[0] + offset[1]*along[1] + offset[2]*along[2]
		var at geom.Vec3
		for i := range at {
			at[i] = f.Surface.Origin[i] - depth*along[i]
		}
		if !slices.ContainsFunc(out, func(a geom.Vec3) bool { return a.Sub(at).Len() <= axisTolerance }) {
			out = append(out, at)
		}
	}
	return out
}

// Positions lists the world position of every hole centre.
func (h Hole) Positions() []geom.Vec3 {
	def := h.X.Inputs.Position
	var out []geom.Vec3
	if def.SketchPoint != nil {
		out = append(out, def.SketchPoint.World)
	}
	if def.SketchPoints != nil {
		for _, p := range def.SketchPoints.Items {
			out = append(out, p.World)
		}
	}
	if single := h.X.Props.Position; len(out) == 0 && single != nil {
		out = append(out, single.MM)
		if slices.ContainsFunc(h.axes, func(a geom.Vec3) bool { return a.Sub(single.MM).Len() <= axisTolerance }) {
			out = h.axes
		}
	}
	return out
}

func (s Step) Hole() (Hole, error) {
	var h Hole
	if err := s.Decode(&h); err != nil {
		return h, err
	}
	h.axes = h.axesOf(s.Faces)
	if len(h.Positions()) == 0 {
		return h, s.Missing("x.inputs.holePositionDefinition", "no hole position recorded")
	}
	return h, nil
}

type Split struct {
	X struct {
		Inputs struct {
			Bodies bodyList `json:"splitBodies"`
			Tool   struct {
				Kind   string     `json:"_"`
				Type   string     `json:"type"`
				Token  string     `json:"token"`
				Sketch string     `json:"sketch"`
				Origin geom.Vec3  `json:"origin"`
				Normal geom.Vec3  `json:"normal"`
				Face   FaceRecord `json:"face"`
			} `json:"splittingTool"`
		} `json:"inputs"`
		Props struct {
			Extended bool `json:"isSplittingToolExtended"`
		} `json:"props"`
	} `json:"x"`
}

func (p Split) Bodies() []string   { return p.X.Inputs.Bodies.Names() }
func (p Split) ToolKind() string   { return p.X.Inputs.Tool.Kind }
func (p Split) ToolToken() string  { return p.X.Inputs.Tool.Token }
func (p Split) ToolSketch() string { return p.X.Inputs.Tool.Sketch }
func (p Split) Extended() bool     { return p.X.Props.Extended }
func (p Split) ToolPlane() (origin, normal geom.Vec3) {
	return p.X.Inputs.Tool.Origin, p.X.Inputs.Tool.Normal
}
func (p Split) ToolFace() FaceRecord { return p.X.Inputs.Tool.Face }

func (s Step) Split() (Split, error) {
	var sp Split
	if err := s.Decode(&sp); err != nil {
		return sp, err
	}
	if len(sp.Bodies()) == 0 {
		return sp, s.Missing("x.inputs.splitBodies", "no body to split recorded")
	}
	return sp, nil
}

type JointOrigin struct {
	X struct {
		Props struct {
			Transform struct {
				RowMajorCM []float64 `json:"row_major_cm"`
			} `json:"transform"`
		} `json:"props"`
	} `json:"x"`
}

// Frame returns the joint origin's position and its z and x directions in millimetres, from Fusion's recorded matrix (centimetres, row major).
func (j JointOrigin) Frame() (origin, z, x geom.Vec3) {
	m := j.X.Props.Transform.RowMajorCM
	return geom.Vec3{m[3] * 10, m[7] * 10, m[11] * 10}, geom.Vec3{m[2], m[6], m[10]}, geom.Vec3{m[0], m[4], m[8]}
}

func (s Step) JointOrigin() (JointOrigin, error) {
	var j JointOrigin
	if err := s.Decode(&j); err != nil {
		return j, err
	}
	if len(j.X.Props.Transform.RowMajorCM) != 16 {
		return j, s.Missing("x.props.transform", "no joint origin matrix recorded")
	}
	return j, nil
}

type Move struct {
	X struct {
		Inputs struct {
			Entities bodyList `json:"inputEntities"`
		} `json:"inputs"`
		Props struct {
			Definition struct {
				Transform struct {
					RowMajorCM []float64 `json:"row_major_cm"`
				} `json:"transform"`
			} `json:"definition"`
		} `json:"props"`
	} `json:"x"`
}

func (m Move) Bodies() []string { return m.X.Inputs.Entities.Names() }

func (m Move) OnlyBodies() bool {
	for _, item := range m.X.Inputs.Entities.Items {
		if item.Kind != "body" {
			return false
		}
	}
	return len(m.X.Inputs.Entities.Items) > 0
}

// MatrixMM converts Fusion's row-major 4x4 matrix, whose translation is in centimetres.
func (m Move) MatrixMM() []float64 {
	out := append([]float64(nil), m.X.Props.Definition.Transform.RowMajorCM...)
	for _, i := range []int{3, 7, 11} {
		out[i] *= 10
	}
	return out
}

func (s Step) Move() (Move, error) {
	var m Move
	if err := s.Decode(&m); err != nil {
		return m, err
	}
	if len(m.X.Props.Definition.Transform.RowMajorCM) != 16 {
		return m, s.Missing("x.props.definition.transform", "no move matrix recorded")
	}
	return m, nil
}

type Shell struct {
	Thickness Quantity `json:"thickness"`
	X         struct {
		Inputs struct {
			Entities struct {
				Items []struct {
					Face FaceRecord `json:"face"`
				} `json:"items"`
			} `json:"inputEntities"`
		} `json:"inputs"`
		Props struct {
			Inside       *paramRef `json:"insideThickness"`
			Outside      *paramRef `json:"outsideThickness"`
			TangentChain bool      `json:"isTangentChain"`
		} `json:"props"`
	} `json:"x"`
}

func (s Shell) TangentChain() bool { return s.X.Props.TangentChain }

func (s Shell) Faces() []FaceRecord {
	out := make([]FaceRecord, 0, len(s.X.Inputs.Entities.Items))
	for _, it := range s.X.Inputs.Entities.Items {
		if it.Face.Body != "" {
			out = append(out, it.Face)
		}
	}
	return out
}

// Direction reports which side the wall goes; a wall on both sides is not supported.
func (s Shell) Direction() (string, bool) {
	inside, outside := exprOf(s.X.Props.Inside) != "", exprOf(s.X.Props.Outside) != ""
	switch {
	case inside && !outside:
		return "inside", true
	case outside && !inside:
		return "outside", true
	}
	return "", false
}

func (s Step) Shell() (Shell, error) {
	var sh Shell
	if err := s.Decode(&sh); err != nil {
		return sh, err
	}
	if len(sh.Faces()) == 0 {
		return sh, s.Missing("x.inputs.inputEntities", "no face to remove recorded")
	}
	return sh, nil
}

type Thread struct {
	FacePoints []geom.Vec3 `json:"face_points"`
	Thread     struct {
		FullLength  string `json:"full_length"`
		Designation string `json:"designation"`
		Class       string `json:"class"`
		Length      Expr   `json:"length"`
		Offset      Expr   `json:"offset"`
	} `json:"thread"`
	X struct {
		Props struct {
			Modeled bool `json:"isModeled"`
			Info    struct {
				Internal bool    `json:"isInternal"`
				MajorCm  float64 `json:"majorDiameter"`
				MinorCm  float64 `json:"minorDiameter"`
			} `json:"threadInfo"`
		} `json:"props"`
	} `json:"x"`
}

func (s Step) Thread() (Thread, error) {
	var th Thread
	if err := s.Decode(&th); err != nil {
		return th, err
	}
	if th.Thread.Designation == "" {
		return th, s.Missing("thread.designation", "no thread size recorded")
	}
	return th, nil
}

type Loft struct {
	Operation Operation `json:"operation"`
	X         struct {
		Props struct {
			Sections struct {
				Items []struct {
					Entity struct {
						Kind   string  `json:"_"`
						Sketch string  `json:"sketch"`
						Area   float64 `json:"area_mm2"`
					} `json:"entity"`
				} `json:"items"`
			} `json:"loftSections"`
		} `json:"props"`
	} `json:"x"`
}

func (s Step) Loft() (Loft, error) {
	var lf Loft
	if err := s.Decode(&lf); err != nil {
		return lf, err
	}
	if len(lf.X.Props.Sections.Items) < 2 {
		return lf, s.Missing("x.props.loftSections", "fewer than two sections recorded")
	}
	return lf, nil
}

type Revolve struct {
	Operation Operation       `json:"operation"`
	Profiles  []ProfileRecord `json:"profiles"`
	X         struct {
		Props struct {
			Axis struct {
				Kind      string    `json:"_"`
				Sketch    string    `json:"sketch"`
				Token     string    `json:"token"`
				Origin    geom.Vec3 `json:"origin"`
				Direction geom.Vec3 `json:"direction"`
			} `json:"axis"`
			Extent struct {
				Type      string    `json:"type"`
				Angle     *paramRef `json:"angle"`
				Symmetric bool      `json:"isSymmetric"`
			} `json:"extentDefinition"`
		} `json:"props"`
	} `json:"x"`
}

func (s Step) Revolve() (Revolve, error) {
	var r Revolve
	if err := s.Decode(&r); err != nil {
		return r, err
	}
	if len(r.Profiles) == 0 {
		return r, s.Missing("profiles", "no revolve profile recorded")
	}
	return r, nil
}

func (r Revolve) Angle() string { return exprOf(r.X.Props.Extent.Angle) }

type Scale struct {
	X struct {
		Inputs struct {
			Entities bodyList `json:"inputEntities"`
			Point    struct {
				MM geom.Vec3 `json:"mm"`
			} `json:"point"`
		} `json:"inputs"`
		Props struct {
			Uniform bool      `json:"isUniform"`
			Factor  *paramRef `json:"scaleFactor"`
		} `json:"props"`
	} `json:"x"`
}

func (sc Scale) Bodies() []string  { return sc.X.Inputs.Entities.Names() }
func (sc Scale) Origin() geom.Vec3 { return sc.X.Inputs.Point.MM }
func (sc Scale) Uniform() bool     { return sc.X.Props.Uniform }
func (sc Scale) Factor() string    { return exprOf(sc.X.Props.Factor) }

func (s Step) Scale() (Scale, error) {
	var sc Scale
	if err := s.Decode(&sc); err != nil {
		return sc, err
	}
	if len(sc.Bodies()) == 0 || sc.Factor() == "" {
		return sc, s.Missing("x.inputs.inputEntities", "no scaled body or factor recorded")
	}
	return sc, nil
}

type Mirror struct {
	X struct {
		Inputs struct {
			Entities bodyList `json:"inputEntities"`
		} `json:"inputs"`
		Props struct {
			Combine bool `json:"isCombine"`
			Plane   struct {
				Origin geom.Vec3 `json:"origin"`
				Normal geom.Vec3 `json:"normal"`
			} `json:"mirrorPlane"`
		} `json:"props"`
	} `json:"x"`
}

func (m Mirror) Bodies() []string              { return m.X.Inputs.Entities.Names() }
func (m Mirror) Combine() bool                 { return m.X.Props.Combine }
func (m Mirror) Plane() (geom.Vec3, geom.Vec3) { return m.X.Props.Plane.Origin, m.X.Props.Plane.Normal }

func (s Step) Mirror() (Mirror, error) {
	var m Mirror
	if err := s.Decode(&m); err != nil {
		return m, err
	}
	if len(m.Bodies()) == 0 || slices.Contains(m.Bodies(), "") {
		return m, s.Missing("x.inputs.inputEntities", "no mirrored body recorded")
	}
	if _, normal := m.Plane(); normal == (geom.Vec3{}) {
		return m, s.Missing("x.props.mirrorPlane", "no mirror plane recorded")
	}
	return m, nil
}

type PathCurve struct {
	Token  string `json:"token"`
	Sketch string `json:"sketch"`
}

type PathPattern struct {
	X struct {
		Inputs struct {
			Entities bodyList `json:"inputEntities"`
		} `json:"inputs"`
		Props struct {
			Quantity     *paramRef `json:"quantity"`
			Distance     *paramRef `json:"distance"`
			DistanceType int       `json:"patternDistanceType"`
			Start        float64   `json:"startPoint"`
			Flipped      bool      `json:"isFlipDirection"`
			Symmetric    bool      `json:"isSymmetric"`
			AlongPath    bool      `json:"isOrientationAlongPath"`
			Path         struct {
				Items []struct {
					Entity PathCurve `json:"entity"`
				} `json:"items"`
			} `json:"path"`
		} `json:"props"`
	} `json:"x"`
}

func (p PathPattern) Bodies() []string        { return p.X.Inputs.Entities.Names() }
func (p PathPattern) CountExpression() string { return exprOf(p.X.Props.Quantity) }
func (p PathPattern) Distance() string        { return exprOf(p.X.Props.Distance) }
func (p PathPattern) ByExtent() bool          { return p.X.Props.DistanceType == 0 }
func (p PathPattern) Start() float64          { return p.X.Props.Start }
func (p PathPattern) Flipped() bool           { return p.X.Props.Flipped }
func (p PathPattern) Symmetric() bool         { return p.X.Props.Symmetric }
func (p PathPattern) AlongPath() bool         { return p.X.Props.AlongPath }

func (p PathPattern) Count() int {
	n, _ := strconv.Atoi(p.CountExpression())
	return n
}

func (p PathPattern) Path() []PathCurve {
	out := make([]PathCurve, len(p.X.Props.Path.Items))
	for i, it := range p.X.Props.Path.Items {
		out[i] = it.Entity
	}
	return out
}

func (s Step) PathPattern() (PathPattern, error) {
	var p PathPattern
	if err := s.Decode(&p); err != nil {
		return p, err
	}
	if len(p.Bodies()) == 0 || slices.Contains(p.Bodies(), "") || len(p.Path()) == 0 || p.Count() < 2 {
		return p, s.Missing("x.props.path", "no patterned body, path or plain count recorded")
	}
	return p, nil
}

type vectorRef struct {
	V geom.Vec3 `json:"v"`
}

type PatternDirection struct {
	Vector        geom.Vec3
	Count, Extent string
}

type RectangularPattern struct {
	X struct {
		Inputs struct {
			Entities struct {
				Items []struct {
					Type string `json:"type"`
					Name string `json:"name"`
				} `json:"items"`
			} `json:"inputEntities"`
		} `json:"inputs"`
		Props struct {
			DirectionOne *vectorRef `json:"directionOne"`
			DirectionTwo *vectorRef `json:"directionTwo"`
			QuantityOne  *paramRef  `json:"quantityOne"`
			QuantityTwo  *paramRef  `json:"quantityTwo"`
			DistanceOne  *paramRef  `json:"distanceOne"`
			DistanceTwo  *paramRef  `json:"distanceTwo"`
			DistanceType int        `json:"patternDistanceType"`
			SymmetricOne bool       `json:"isSymmetricInDirectionOne"`
			SymmetricTwo bool       `json:"isSymmetricInDirectionTwo"`
		} `json:"props"`
	} `json:"x"`
}

func (p RectangularPattern) ByExtent() bool  { return p.X.Props.DistanceType == 0 }
func (p RectangularPattern) Symmetric() bool { return p.X.Props.SymmetricOne || p.X.Props.SymmetricTwo }

// Features returns the patterned feature names, empty when the selection holds anything else.
func (p RectangularPattern) Features() []string {
	var names []string
	for _, it := range p.X.Inputs.Entities.Items {
		if !strings.HasSuffix(it.Type, "Feature") || it.Name == "" {
			return nil
		}
		names = append(names, it.Name)
	}
	return names
}

func (p RectangularPattern) Directions() []PatternDirection {
	q := p.X.Props
	out := []PatternDirection{{Count: exprOf(q.QuantityOne), Extent: exprOf(q.DistanceOne)}, {Count: exprOf(q.QuantityTwo), Extent: exprOf(q.DistanceTwo)}}
	for i, v := range []*vectorRef{q.DirectionOne, q.DirectionTwo} {
		if v != nil {
			out[i].Vector = v.V
		}
	}
	return out
}

func (s Step) RectangularPattern() (RectangularPattern, error) {
	var p RectangularPattern
	if err := s.Decode(&p); err != nil {
		return p, err
	}
	if len(p.Features()) == 0 {
		return p, s.Missing("x.inputs.inputEntities", "only patterns of features are converted")
	}
	for _, d := range p.Directions() {
		if d.Count != "1" && (d.Vector == (geom.Vec3{}) || d.Count == "" || d.Extent == "") {
			return p, s.Missing("x.props", "no direction, count or extent recorded")
		}
	}
	return p, nil
}

type Draft struct {
	X struct {
		Inputs struct {
			Faces struct {
				Items []struct {
					Face FaceRecord `json:"face"`
				} `json:"items"`
			} `json:"inputFaces"`
			Plane struct {
				Face struct {
					Surface struct {
						Origin geom.Vec3 `json:"origin"`
						Normal geom.Vec3 `json:"normal"`
					} `json:"surface"`
				} `json:"face"`
			} `json:"plane"`
		} `json:"inputs"`
		Props struct {
			Definition struct {
				Type  string    `json:"type"`
				Angle *paramRef `json:"angle"`
			} `json:"draftDefinition"`
		} `json:"props"`
	} `json:"x"`
}

func (d Draft) Angle() string  { return exprOf(d.X.Props.Definition.Angle) }
func (d Draft) OneAngle() bool { return d.X.Props.Definition.Type == "AngleExtentDefinition" }
func (d Draft) Neutral() (geom.Vec3, geom.Vec3) {
	return d.X.Inputs.Plane.Face.Surface.Origin, d.X.Inputs.Plane.Face.Surface.Normal
}

func (d Draft) Faces() []FaceRecord {
	out := make([]FaceRecord, 0, len(d.X.Inputs.Faces.Items))
	for _, it := range d.X.Inputs.Faces.Items {
		out = append(out, it.Face)
	}
	return out
}

func (s Step) Draft() (Draft, error) {
	var d Draft
	if err := s.Decode(&d); err != nil {
		return d, err
	}
	if len(d.X.Inputs.Faces.Items) == 0 || d.Angle() == "" {
		return d, s.Missing("x.inputs.inputFaces", "no drafted face or angle recorded")
	}
	if _, normal := d.Neutral(); normal == (geom.Vec3{}) {
		return d, s.Missing("x.inputs.plane", "no planar neutral face recorded")
	}
	return d, nil
}
