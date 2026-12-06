package outlook

import "math"

// Fixed thresholds of the pace notifications (§3.17, HYP#68): constants, not
// settings.
const (
	overuseFrom     = 115
	overuseStep     = 10
	underuseElapsed = 0.75
	underuseBelow   = 80
	almostOutFrom   = 98
)

// AlmostOut is true for a window used at 98 ≤ x < 100 (D-3.34): the last
// warning before the quota ends. At 100 it would say nothing new.
func AlmostOut(used float64) bool {
	return used >= almostOutFrom && used < 100
}

// Overuse is a projection past the quota by the reset (D-3.31).
type Overuse struct {
	// Projection is Π, the projection it was read from.
	Projection float64
	// Step is ⌊(Π − 115) / 10⌋: 0 from 115, 1 from 125, …
	Step int
}

// OveruseOf returns the over-use of a window used at x with projection Π
// (D-3.31). usable is false for a preliminary projection or a reset not
// ahead: then, under 115, or with the quota exhausted there is none.
func OveruseOf(used, projection float64, usable bool) (Overuse, bool) {
	if !usable || used >= 100 || projection < overuseFrom {
		return Overuse{}, false
	}
	return Overuse{Projection: projection, Step: int(math.Floor((projection - overuseFrom) / overuseStep))}, true
}

// Underuse is a quota a good part of which would go unused (D-3.33).
type Underuse struct {
	// Unused is 100 − Π, Left is 100 − x.
	Unused float64
	Left   float64
}

// UnderuseOf returns the under-use of a day-based window with a projection
// that is not preliminary (the caller checks both): three quarters of its
// working units gone (E / N ≥ 0.75) and Π < 80 (D-3.33).
func UnderuseOf(used, projection, elapsedUnits, totalUnits float64) (Underuse, bool) {
	if totalUnits <= 0 || elapsedUnits/totalUnits < underuseElapsed || projection >= underuseBelow {
		return Underuse{}, false
	}
	return Underuse{Unused: 100 - projection, Left: 100 - used}, true
}
