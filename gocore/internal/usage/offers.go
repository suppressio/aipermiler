package usage

import (
	"slices"
	"time"
)

// ChangePoint is one instant after From at which the factor in force for the
// window changes, with the factor from that instant on (#546).
type ChangePoint struct {
	At     time.Time
	Factor float64
}

// FutureChanges returns the change points of the factor in force for windowID
// after from, built on FactorAt: every offer bound after from at which the
// factor differs from the one in force just before it. Sorted by At, without
// duplicates. The caller turns them into the window's recorded timeline.
func FutureChanges(provider, manual []Offer, windowID string, from time.Time) []ChangePoint {
	var bounds []time.Time
	for _, offers := range [][]Offer{provider, manual} {
		for _, o := range offers {
			if !slices.Contains(o.Windows, windowID) {
				continue
			}
			if o.StartsAt != nil && o.StartsAt.After(from) {
				bounds = append(bounds, *o.StartsAt)
			}
			if o.EndsAt != nil && o.EndsAt.After(from) {
				bounds = append(bounds, *o.EndsAt)
			}
		}
	}
	slices.SortFunc(bounds, time.Time.Compare)
	bounds = slices.Compact(bounds)
	var out []ChangePoint
	previous := from
	for _, bound := range bounds {
		before := FactorAt(provider, manual, windowID, previous)
		after := FactorAt(provider, manual, windowID, bound)
		if after != before {
			out = append(out, ChangePoint{At: bound, Factor: after})
		}
		previous = bound
	}
	return out
}
