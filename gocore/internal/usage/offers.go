package usage

import (
	"slices"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/pacing/quotaperiod"
)

// FutureChanges returns the change points of the factor in force for windowID
// after from, built on FactorAt: every offer bound after from at which the
// factor differs from the one in force just before it, as the timeline's
// FactorChange — the one place the change-point function and the conversion
// live in. Sorted by At, without duplicates.
func FutureChanges(provider, manual []Offer, windowID string, from time.Time) []quotaperiod.FactorChange {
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
	var out []quotaperiod.FactorChange
	previous := from
	for _, bound := range bounds {
		before := FactorAt(provider, manual, windowID, previous)
		after := FactorAt(provider, manual, windowID, bound)
		if after != before {
			out = append(out, quotaperiod.FactorChange{At: bound, Factor: after})
		}
		previous = bound
	}
	return out
}
