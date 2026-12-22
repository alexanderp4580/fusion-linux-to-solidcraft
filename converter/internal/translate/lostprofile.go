package translate

import (
	"fmt"
	"math"

	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
)

// lostBoxProfile redraws the rectangle of a first extrude whose sketch Fusion no longer holds; only a box leaves no doubt about its shape.
func lostBoxProfile(w World, s timeline.Step, e timeline.Extrude) (Plan, bool) {
	created, _ := timeline.Delta(w.Recorded(), s.BodiesAfter)
	if len(e.Profiles) != 0 || len(e.ProfileFaces) != 0 || e.Operation != timeline.OpNew || e.Symmetric() ||
		supportedExtent(s, e) != nil || len(created) != 1 || len(s.BodiesAfter) != 1 {
		return Plan{}, false
	}
	body := s.BodiesAfter[0]
	low, high := body.BBox[0], body.BBox[1]
	size := [3]float64{high[0] - low[0], high[1] - low[1], high[2] - low[2]}
	if body.Faces != 6 || math.Abs(size[0]*size[1]*size[2]-body.Volume) > 1e-6*body.Volume {
		return Plan{}, false
	}
	axis := -1
	for i, length := range size {
		if math.Abs(length-math.Abs(e.Distance.ValueMM)) <= 1e-6 {
			axis = i
		}
	}
	if axis < 0 {
		return Plan{}, false
	}
	u, v := (axis+1)%3, (axis+2)%3
	var xDir, yDir [3]float64
	xDir[u], yDir[v] = 1, 1
	name := s.Name + " profile"
	commands := []sc.Command{cmd("sketch.create", map[string]any{"name": name, "plane": map[string]any{"origin": []float64{low[0], low[1], low[2]}, "x_dir": xDir[:], "y_dir": yDir[:]}})}
	corners := [][]float64{{0, 0}, {size[u], 0}, {size[u], size[v]}, {0, size[v]}}
	for i, from := range corners {
		commands = append(commands, cmd("sketch.line", map[string]any{"points": [][]float64{from, corners[(i+1)%4]}, "ids": []string{CurveID(i)}}))
	}
	commands = append(commands, cmd("sketch.finish", map[string]any{}), cmd("solid.extrude", map[string]any{"sketch": name, "profiles": []int{0},
		"distance": unsigned(e.Distance.Expression), "operation": "new", "body_name": created[0], "name": s.Name}))
	return single(fmt.Sprintf("extrude a %g x %g mm rectangle redrawn from the body: Fusion no longer holds this sketch", size[u], size[v]), commands...), true
}
