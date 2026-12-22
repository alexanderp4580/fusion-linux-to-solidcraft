package translate

import (
	"reflect"
	"testing"

	"fusionexport/converter/internal/timeline"
)

func periodicCurve(last [3]float64) timeline.Curve {
	return timeline.Curve{Type: "fixed_spline", Nurbs: &timeline.Nurbs{Degree: 2, Periodic: true,
		Knots:         []float64{0, 0, 1, 2, 3},
		ControlPoints: [][3]float64{{0, 0}, {10, 0}, {10, 10}, {0, 10}, last}}}
}

func TestPeriodicSplineRecordedWithoutItsEndKnotsIsDrawnClamped(t *testing.T) {
	got, err := splineCommand(timeline.Step{Name: "Sketch2"}, 0, periodicCurve([3]float64{0, 0}))
	if err != nil {
		t.Fatal(err)
	}

	want := []float64{0, 0, 0, 1, 2, 3, 3, 3}
	if got.ID != "sketch.spline.control_knots" || !reflect.DeepEqual(got.Params["knots"], want) {
		t.Errorf("command = %s %v, want knots %v", got.ID, got.Params["knots"], want)
	}
}

func TestPeriodicSplineThatDoesNotCloseOnItsFirstPointIsUnsupported(t *testing.T) {
	if _, err := splineCommand(timeline.Step{Name: "Sketch2"}, 0, periodicCurve([3]float64{5, 5})); err == nil {
		t.Fatal("an open control polygon must not be read as a clamped closed spline")
	}
}
