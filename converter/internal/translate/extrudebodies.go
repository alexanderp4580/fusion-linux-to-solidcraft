package translate

import (
	"context"
	"fmt"
	"math"
	"slices"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/identity"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
)

// extrudeBodies builds one new-body extrude that Fusion ended with several bodies.
func extrudeBodies(ctx context.Context, w World, s timeline.Step, e timeline.Extrude, created []string) (Plan, error) {
	sketchName := e.Profiles[0].Sketch
	picks, err := matchRegions(ctx, w, s, sketchName, e.Profiles)
	if err != nil {
		return Plan{}, err
	}
	rec, ok := w.SketchRecord(sketchName)
	if !ok {
		return Plan{}, s.Missing("profiles", "sketch "+sketchName+" is not recorded")
	}
	bodies := slices.DeleteFunc(slices.Clone(s.BodiesAfter), func(b timeline.Body) bool { return !slices.Contains(created, b.Name) })
	groups, ok := identity.GroupPrisms(prisms(rec, e), bodies)
	if !ok {
		return Plan{}, unsupported(s, fmt.Sprintf("the profiles do not explain the %d new bodies", len(bodies)))
	}
	params := func(name string, profiles []int) map[string]any {
		return map[string]any{"sketch": sketchName, "profiles": profiles, "distance": e.Distance.Expression,
			"operation": "new", "exact_regions": true, "name": name}
	}
	var cmds []sc.Command
	if len(bodies) == len(picks) {
		order, names := pairNames(picks, groups, bodies)
		one := params(s.Name, order)
		one["body_names"], one["touching"] = names, "separate"
		cmds = []sc.Command{cmd("solid.extrude", one)}
	} else {
		for i, group := range groups {
			regions := make([]int, len(group))
			for k, p := range group {
				regions[k] = picks[p]
			}
			descending(regions)
			name := s.Name
			if i > 0 {
				name = fmt.Sprintf("%s (%d)", s.Name, i+1)
			}
			each := params(name, regions)
			each["body_name"], each["touching"] = bodies[i].Name, "one_body"
			cmds = append(cmds, cmd("solid.extrude", each))
		}
	}
	return single(fmt.Sprintf("extrude %d profiles of %s into %d bodies", len(picks), sketchName, len(bodies)), cmds...), nil
}

// pairNames orders the regions as every extrude does and lists each region's body name in the same order.
func pairNames(picks []int, groups [][]int, bodies []timeline.Body) ([]int, []string) {
	nameOf := map[int]string{}
	for i, group := range groups {
		nameOf[picks[group[0]]] = bodies[i].Name
	}
	order := slices.Clone(picks)
	descending(order)
	names := make([]string, len(order))
	for i, region := range order {
		names[i] = nameOf[region]
	}
	return order, names
}

func prisms(rec timeline.SketchRecord, e timeline.Extrude) []identity.Prism {
	origin, x, y := planeOf(rec)
	sweep := x.Cross(y).Scale(e.Distance.ValueMM)
	out := make([]identity.Prism, len(e.Profiles))
	for i, p := range e.Profiles {
		var box geom.BBox
		for corner := range 4 {
			u, v := p.BBox[corner&1][0], p.BBox[corner>>1][1]
			at := origin.Add(x.Scale(u)).Add(y.Scale(v))
			end := at.Add(sweep)
			if corner == 0 {
				box = geom.BBox{at, at}
			}
			box = identity.Union(identity.Union(box, geom.BBox{at, at}), geom.BBox{end, end})
		}
		out[i] = identity.Prism{Box: box, Volume: p.Area * math.Abs(e.Distance.ValueMM)}
	}
	return out
}
