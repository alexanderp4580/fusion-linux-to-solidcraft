package identity

import (
	"fmt"

	"fusionexport/converter/internal/geom"
	"fusionexport/converter/internal/sc"
	"fusionexport/converter/internal/timeline"
)

const (
	profileAreaAbs      = 1e-6
	profileAreaRel      = 1e-7
	profileCentroidDist = 0.05
	// Fusion measures profile areas at low accuracy, which shows on regions bounded by splines.
	coarseAreaRel      = 2e-4
	coarseCentroidDist = 0.01
)

// MatchProfiles returns, for each recorded profile, the index of the one built region with the same area and centroid.
// Two recorded profiles may never take the same region. The recorded point is a centroid and can lie in another region, so it is not used.
func MatchProfiles(recorded []timeline.ProfileRecord, built []sc.Profile) ([]int, error) {
	picks := make([]int, len(recorded))
	taken := make(map[int]int)
	for i, rec := range recorded {
		hits := regionsLike(rec, built, profileAreaRel, profileCentroidDist)
		if len(hits) == 0 {
			hits = regionsLike(rec, built, coarseAreaRel, coarseCentroidDist)
		}
		desc := fmt.Sprintf("profile %d of sketch %s (area %.6f, sketch centroid %v)", i, rec.Sketch, rec.Area, rec.SketchCentroid())
		switch len(hits) {
		case 0:
			return nil, &NoMatchError{Kind: "profile region", Recorded: desc, Nearest: nearestProfile(rec, built), Distance: nearestProfileDistance(rec, built)}
		case 1:
		default:
			return nil, &AmbiguityError{Kind: "profile region", Recorded: desc, Candidates: indexNames(hits)}
		}
		if other, dup := taken[hits[0]]; dup {
			return nil, &AmbiguityError{Kind: "profile region", Recorded: desc,
				Candidates: []string{fmt.Sprintf("region %d is also the match of recorded profile %d", hits[0], other)}}
		}
		taken[hits[0]] = i
		picks[i] = hits[0]
	}
	return picks, nil
}

func regionsLike(rec timeline.ProfileRecord, built []sc.Profile, areaRel, centroidDist float64) []int {
	var hits []int
	for _, b := range built {
		if geom.Within(b.Area, rec.Area, profileAreaAbs, areaRel) && b.Centroid.Dist(rec.SketchCentroid()) <= centroidDist {
			hits = append(hits, b.Index)
		}
	}
	return hits
}

func nearestProfile(rec timeline.ProfileRecord, built []sc.Profile) string {
	best, _ := closestProfile(rec, built)
	if best < 0 {
		return ""
	}
	return fmt.Sprintf("region %d (area %.6f)", best, built[indexOf(built, best)].Area)
}

func nearestProfileDistance(rec timeline.ProfileRecord, built []sc.Profile) float64 {
	_, d := closestProfile(rec, built)
	return d
}

func closestProfile(rec timeline.ProfileRecord, built []sc.Profile) (int, float64) {
	best, bestDist := -1, 0.0
	for _, b := range built {
		if !geom.Within(b.Area, rec.Area, profileAreaAbs, profileAreaRel) {
			continue
		}
		if d := b.Centroid.Dist(rec.SketchCentroid()); best < 0 || d < bestDist {
			best, bestDist = b.Index, d
		}
	}
	return best, bestDist
}

func indexOf(built []sc.Profile, index int) int {
	for i, b := range built {
		if b.Index == index {
			return i
		}
	}
	return 0
}

func indexNames(indexes []int) []string {
	out := make([]string, len(indexes))
	for i, n := range indexes {
		out[i] = fmt.Sprintf("region %d", n)
	}
	return out
}
