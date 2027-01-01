package quotaperiod_test

import (
	"testing"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/pacing/quotaperiod"
)

// D-3.37: on the day a billing cycle resets, which W does not count (D-2.2), the
// weighted units count nothing of today either, like the plain ones.
func TestWeightedUnitsOnTheDayOfTheReset(t *testing.T) {
	t.Parallel()
	at := func(day, hour int) time.Time { return time.Date(2026, time.October, day, hour, 0, 0, 0, time.UTC) }
	p := quotaperiod.Period{Kind: quotaperiod.BillingCycle, Start: at(1, 15), End: at(30, 15)}
	schedule := quotaperiod.Schedule{Enabled: true, Days: [7]float64{1, 1, 1, 1, 1, 1, 1}, HoursPerDay: 8}
	now := at(30, 10)
	timeline := quotaperiod.NewTimeline([]quotaperiod.FactorChange{{At: at(1, 15), Factor: 2}, {At: at(20, 0), Factor: 1}}, now, nil, 1)
	plain, _ := p.Units(now, time.UTC, schedule, nil, nil)
	weighted, _ := p.Units(now, time.UTC, schedule, nil, timeline.Weight(p.Start, p.End, 1))
	if plain.FromToday != 0 || weighted.FromToday != 0 || weighted.Remaining != 0 {
		t.Errorf("U = %v, U' = %v, R' = %v, want 0", plain.FromToday, weighted.FromToday, weighted.Remaining)
	}
}
