package quotaperiod_test

import (
	"testing"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/pacing/quotaperiod"
)

// D-3.37: on the day a billing cycle resets, which W does not count (D-2.2), the
// weighted units count nothing of today either, and R' is never negative (I-15).
func TestWeightedUnitsOnTheDayOfTheReset(t *testing.T) {
	t.Parallel()
	at := func(day, hour int) time.Time { return time.Date(2026, time.October, day, hour, 0, 0, 0, time.UTC) }
	p := quotaperiod.Period{Kind: quotaperiod.BillingCycle, Start: at(1, 15), End: at(30, 15)}
	now := at(30, 10)
	timeline := quotaperiod.NewTimeline([]quotaperiod.FactorChange{{At: at(1, 15), Factor: 2}, {At: at(20, 0), Factor: 1}}, now, nil, 1)
	worked := 3.0
	for name, schedule := range map[string]quotaperiod.Schedule{
		"schedule":    {Enabled: true, Days: [7]float64{1, 1, 1, 1, 1, 1, 1}, HoursPerDay: 8},
		"no schedule": {HoursPerDay: 8},
	} {
		w, _ := p.Units(now, time.UTC, schedule, &worked, timeline.Weight(p.Start, p.End, 1))
		if w.FromToday != 0 || w.Remaining != 0 || w.TodayElapsed != 0 || w.Total != w.Elapsed {
			t.Errorf("%s: %+v, want U' = R' = e' = 0 and N' = E'", name, w)
		}
	}
}
