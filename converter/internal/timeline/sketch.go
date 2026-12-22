package timeline

import (
	"math"

	"fusionexport/converter/internal/geom"
)

type PlaneRef struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
}

type Curve struct {
	Type           string            `json:"type"`
	Construction   bool              `json:"construction"`
	Reference      bool              `json:"reference"`
	Fixed          bool              `json:"fixed"`
	Linked         bool              `json:"linked"`
	Token          string            `json:"token"`
	Start          *geom.Vec2        `json:"start"`
	End            *geom.Vec2        `json:"end"`
	Center         *geom.Vec2        `json:"center"`
	Radius         float64           `json:"radius_mm"`
	PointTokens    map[string]string `json:"point_tokens"`
	Nurbs          *Nurbs            `json:"nurbs"`
	PointTokenList []string          `json:"point_token_list"`
}

// Nurbs is a recorded B-spline curve in sketch coordinates.
type Nurbs struct {
	ControlPoints [][3]float64 `json:"control_points"`
	Degree        int          `json:"degree"`
	Knots         []float64    `json:"knots"`
	Rational      bool         `json:"rational"`
	Periodic      bool         `json:"periodic"`
	Weights       []float64    `json:"weights"`
}

// UnitWeights reports whether every control point has weight 1, so the curve is a plain B-spline even when Fusion calls it rational.
func (n Nurbs) UnitWeights() bool {
	for _, w := range n.Weights {
		if w < 1-1e-12 || w > 1+1e-12 {
			return false
		}
	}
	return true
}

// ZeroLength reports a line whose ends are the same point. It has no geometry and SolidCraft refuses to draw it.
func (c Curve) ZeroLength() bool {
	return c.Type == "line" && c.Start != nil && c.End != nil && math.Hypot(c.Start[0]-c.End[0], c.Start[1]-c.End[1]) < 1e-9
}

type SketchPoint struct {
	Token  string     `json:"token"`
	At     *geom.Vec2 `json:"at"`
	Fixed  bool       `json:"fixed"`
	Linked bool       `json:"linked"`
}

// Expr is a recorded value with the expression Fusion keeps for it.
type Expr struct {
	Expression string  `json:"expression"`
	Value      float64 `json:"value"`
}

// Constraint is one geometric constraint. The generating kinds (offset, circular and rectangular pattern) also carry what made them.
type Constraint struct {
	Type string   `json:"type"`
	Refs []string `json:"refs"`

	Parents    []string `json:"parents"`
	Children   []string `json:"children"`
	Distance   *Expr    `json:"distance"`
	Entities   []string `json:"entities"`
	Created    []string `json:"created"`
	CenterPt   string   `json:"center_point"`
	Quantity   *Expr    `json:"quantity"`
	TotalAngle *Expr    `json:"total_angle"`
	Symmetric  bool     `json:"symmetric"`

	DirectionOne string `json:"direction_one"`
	DirectionTwo string `json:"direction_two"`
	QuantityOne  *Expr  `json:"quantity_one"`
	QuantityTwo  *Expr  `json:"quantity_two"`
	DistanceOne  *Expr  `json:"distance_one"`
	DistanceTwo  *Expr  `json:"distance_two"`
	DistanceType int    `json:"distance_type"`
	SymmetricOne bool   `json:"symmetric_one"`
	SymmetricTwo bool   `json:"symmetric_two"`
}

// Source is what a projected (reference) curve was projected from.
type Source struct {
	Kind  string     `json:"kind"`
	Body  string     `json:"body"`
	Point *geom.Vec3 `json:"point"`
}

type Dimension struct {
	Type       string   `json:"type"`
	Expression string   `json:"expression"`
	ValueMM    float64  `json:"value_mm"`
	Name       string   `json:"name"`
	Refs       []string `json:"refs"`

	OffsetParents  []string `json:"offset_parents"`
	OffsetChildren []string `json:"offset_children"`
}

type SketchRecord struct {
	Name             string            `json:"name"`
	Plane            *PlaneRef         `json:"plane"`
	Transform        [16]float64       `json:"transform"`
	Curves           []Curve           `json:"curves"`
	Sources          map[string]Source `json:"reference_sources"`
	Points           []SketchPoint     `json:"points"`
	Constraints      []Constraint      `json:"constraints"`
	Dimensions       []Dimension       `json:"dimensions"`
	FullyConstrained bool              `json:"is_fully_constrained"`
	ProfileCount     int               `json:"profile_count"`
}

type Sketch struct {
	Record SketchRecord `json:"sketch"`
}

func (s Step) Sketch() (SketchRecord, error) {
	var sk Sketch
	if err := s.Decode(&sk); err != nil {
		return SketchRecord{}, err
	}
	if sk.Record.Name == "" {
		return SketchRecord{}, s.Missing("sketch.name", "sketch record missing")
	}
	return sk.Record, nil
}
