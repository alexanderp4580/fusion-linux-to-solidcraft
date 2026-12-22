package geom

import "math"

// Limit is the largest difference that still counts as equal: abs + rel*|recorded|.
func Limit(recorded, abs, rel float64) float64 {
	return abs + rel*math.Abs(recorded)
}

func Within(built, recorded, abs, rel float64) bool {
	return math.Abs(built-recorded) <= Limit(recorded, abs, rel)
}

// AreaLimit allows a recorded area R to differ by Abs + Rel*|R|.
type AreaLimit struct{ Abs, Rel float64 }
