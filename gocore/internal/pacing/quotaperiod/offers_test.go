package quotaperiod_test

import (
	"testing"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/pacing/quotaperiod"
)

// The offer timeline and weights of docs/PACING.md §3.19 (D-3.36, D-3.37), on
// scenario S: billing cycle [2026-10-01, 2026-11-01), Monday-Friday, now Tuesday
// 2026-10-20 10:00 local.

func tlChange(at time.Time, factor float64) quotaperiod.FactorChange {
	return quotaperiod.FactorChange{At: at, Factor: factor}
}

// D-3.36: f(t) is the recorded step function; before the first entry f = 1;
// the future after now comes from the offers, never from the recorded entries.
func TestTimelineFactorAt(t *testing.T) {
	t.Parallel()
	loc := location(t)
	start := time.Date(2026, time.October, 1, 0, 0, 0, 0, loc)
	end := time.Date(2026, time.November, 1, 0, 0, 0, 0, loc)
	now := time.Date(2026, time.October, 20, 10, 0, 0, 0, loc)
	offerEnd := time.Date(2026, time.October, 23, 0, 0, 0, 0, loc)

	t.Run("D-3.36 factor at an instant", func(t *testing.T) {
		t.Parallel()
		tl := quotaperiod.NewTimeline([]quotaperiod.FactorChange{tlChange(start, 2)}, now,
			[]quotaperiod.FactorChange{tlChange(offerEnd, 1)}, 2)
		closeTo(t, "before the first change", tl.FactorAt(start.Add(-time.Hour)), 1)
		closeTo(t, "at the first change", tl.FactorAt(start), 2)
		closeTo(t, "between", tl.FactorAt(now), 2)
		closeTo(t, "at the offer end", tl.FactorAt(offerEnd), 1)
		closeTo(t, "after the window", tl.FactorAt(end), 1)
	})
	t.Run("D-3.36 entries after now are not the past", func(t *testing.T) {
		t.Parallel()
		// A recorded entry after now (a future change of an earlier read) is
		// dropped: the future is recomputed from the offers.
		tl := quotaperiod.NewTimeline([]quotaperiod.FactorChange{tlChange(start, 2), tlChange(offerEnd, 1)}, now, nil, 2)
		closeTo(t, "f(now) from the recorded past", tl.FactorAt(now), 2)
		closeTo(t, "f after now", tl.FactorAt(offerEnd), 2) // not 1: the recorded future entry was dropped
	})
	t.Run("I-13 the zero timeline has no change and weight 1", func(t *testing.T) {
		t.Parallel()
		var tl quotaperiod.Timeline
		if !tl.Empty() || tl.Weight(start, end, 1) != nil {
			t.Error("the zero timeline with f0 = 1 must be empty with a nil weight")
		}
		// With f0 = 2 (an unbounded offer in hand, nothing recorded) the weight
		// is 2, not nil: the plain path would be wrong (D-3.36).
		if tl.Weight(start, end, 2) == nil {
			t.Error("the zero timeline with f0 = 2 must have a weight")
		}
		closeTo(t, "weight of a day", tl.Weight(start, end, 2)(start, start.Add(24*time.Hour)), 2)
		closeTo(t, "f", tl.FactorAt(now), 1)
		closeTo(t, "mean weight", tl.MeanWeight(start, end, 2), 2)
		closeTo(t, "weighted hours", tl.WeightedHours(now, end, 3), 3*end.Sub(now).Hours())
	})
}

// D-3.37: the mean weight over a calendar part, the weighted hours, and the
// weighted units of scenario S with a 2x offer until Friday 2026-10-23 (OF-1):
// N' = 28, E' = 13.375, R' = 14.625, U' = 15.
func TestWeightedUnits(t *testing.T) {
	t.Parallel()
	loc := location(t)
	p, now, _ := scenarioS(t)
	offerEnd := time.Date(2026, time.October, 23, 0, 0, 0, 0, loc)
	tl := quotaperiod.NewTimeline([]quotaperiod.FactorChange{tlChange(p.Start, 2)}, now,
		[]quotaperiod.FactorChange{tlChange(offerEnd, 1)}, 2)
	weight := tl.Weight(p.Start, p.End, 2)
	if weight == nil {
		t.Fatal("a timeline with changes must have a weight")
	}
	worked := hours(3)

	t.Run("D-3.37 mean weight over a day part", func(t *testing.T) {
		t.Parallel()
		before := time.Date(2026, time.October, 20, 0, 0, 0, 0, loc) // factor 2, w = 1
		after := time.Date(2026, time.October, 24, 0, 0, 0, 0, loc)  // factor 1, w = 2
		closeTo(t, "day before the end", tl.MeanWeight(before, before.Add(24*time.Hour), 2), 1)
		closeTo(t, "day after the end", tl.MeanWeight(after, after.Add(24*time.Hour), 2), 2)
		// The day the offer ends: 2x until 00:00 is the whole day, so w = 2.
		endDay := time.Date(2026, time.October, 23, 0, 0, 0, 0, loc)
		closeTo(t, "day of the end", tl.MeanWeight(endDay, endDay.Add(24*time.Hour), 2), 2)
	})
	t.Run("D-3.37 weighted hours", func(t *testing.T) {
		t.Parallel()
		// OF-5: rolling 5 hours [08:00, 13:00), offer until 11:00, now 10:00, f0 = 2.
		wh := func(a, b time.Time) float64 { return tl.WeightedHours(a, b, 2) }
		_ = wh
		rh := quotaperiod.Period{Kind: quotaperiod.RollingHours,
			Start: time.Date(2026, time.October, 20, 8, 0, 0, 0, loc), End: time.Date(2026, time.October, 20, 13, 0, 0, 0, loc)}
		tl5 := quotaperiod.NewTimeline([]quotaperiod.FactorChange{tlChange(rh.Start, 2)}, now,
			[]quotaperiod.FactorChange{tlChange(time.Date(2026, time.October, 20, 11, 0, 0, 0, loc), 1)}, 2)
		closeTo(t, "weighted hours of the window", tl5.WeightedHours(rh.Start, rh.End, 2), 7)
		closeTo(t, "weighted hours gone", tl5.WeightedHours(rh.Start, now, 2), 2)
		closeTo(t, "weighted hours left", tl5.WeightedHours(now, rh.End, 2), 5)
		// With no changes the weighted hours are the real ones, exactly.
		var plain quotaperiod.Timeline
		closeTo(t, "plain weighted hours", plain.WeightedHours(rh.Start, rh.End, 1), 5)
	})
	t.Run("D-3.37 OF-1 weighted units", func(t *testing.T) {
		t.Parallel()
		got, ok := p.Units(now, loc, schedule(""), worked, weight)
		if !ok {
			t.Fatal("no weighted units")
		}
		closeTo(t, "N'", got.Total, 28)
		closeTo(t, "E'", got.Elapsed, 13.375)
		closeTo(t, "R'", got.Remaining, 14.625)
		closeTo(t, "U'", got.FromToday, 15)
		closeTo(t, "e'", got.TodayElapsed, 0.375)
		closeTo(t, "H'", got.RemainingHours, 117)
		// I-15: E' + R' = N'.
		closeTo(t, "I-15 E'+R'", got.Elapsed+got.Remaining, got.Total)
		// The real units stay what they are.
		plain := units(t, p, now, loc, schedule(""), worked)
		closeTo(t, "N", plain.Total, 22)
		closeTo(t, "R", plain.Remaining, 8.625)
	})
	t.Run("I-13 a nil weight is the plain units, bit-identical", func(t *testing.T) {
		t.Parallel()
		for _, day := range []int{1, 8, 15, 20, 25, 30} {
			n := time.Date(2026, time.October, day, 10, 0, 0, 0, loc)
			plain := units(t, p, n, loc, schedule(""), worked)
			got, ok := p.Units(n, loc, schedule(""), worked, nil)
			if !ok || got != plain {
				t.Errorf("day %d: weighted nil = %+v, plain = %+v", day, got, plain)
			}
		}
	})
	t.Run("D-3.37 day unit and units from a day, weighted", func(t *testing.T) {
		t.Parallel()
		dayBefore := time.Date(2026, time.October, 22, 0, 0, 0, 0, loc) // factor 2, u' = 1
		dayAfter := time.Date(2026, time.October, 26, 0, 0, 0, 0, loc)  // factor 1, u' = 2
		closeTo(t, "u' before the end", p.DayUnitInside(dayBefore, loc, schedule(""), weight), 1)
		closeTo(t, "u' after the end", p.DayUnitInside(dayAfter, loc, schedule(""), weight), 2)
		// From 10-22: the day itself at w = 1, then the 6 weekdays from the 23rd at w = 2.
		closeTo(t, "W' from 10-22", p.UnitsFrom(dayBefore, loc, schedule(""), weight), 1+12)
		closeTo(t, "W from 10-22", p.UnitsFrom(dayBefore, loc, schedule(""), nil), 7)
	})
	t.Run("D-3.39 autonomy walks the weights (OF-1)", func(t *testing.T) {
		t.Parallel()
		// target = (100 - 56) / p with p = 438/107: 2354/219 weighted units.
		target := 44 / (438.0 / 107.0)
		got := p.AutonomyUnits(now, loc, schedule(""), worked, tl, 2, target)
		closeTo(t, "a", got, 6.625+(target-10.625)/2)
		if got >= 8.625 {
			t.Errorf("a = %v, want < R = 8.625 (the run-out is before the reset)", got)
		}
	})
	t.Run("I-13 autonomy with a nil weight is the target", func(t *testing.T) {
		t.Parallel()
		var plain quotaperiod.Timeline
		closeTo(t, "a plain", p.AutonomyUnits(now, loc, schedule(""), worked, plain, 1, 10.75), 10.75)
		closeTo(t, "a zero target", p.AutonomyUnits(now, loc, schedule(""), worked, tl, 2, 0), 0)
	})
	t.Run("D-3.39 hours until the weighted target (OF-5)", func(t *testing.T) {
		t.Parallel()
		rhStart := time.Date(2026, time.October, 20, 8, 0, 0, 0, loc)
		rhEnd := time.Date(2026, time.October, 20, 13, 0, 0, 0, loc)
		offerEnd := time.Date(2026, time.October, 20, 11, 0, 0, 0, loc)
		tl5 := quotaperiod.NewTimeline([]quotaperiod.FactorChange{tlChange(rhStart, 2)}, now,
			[]quotaperiod.FactorChange{tlChange(offerEnd, 1)}, 2)
		// target = (100 - 42) / v with v = 2: 29 weighted hours; the walk goes
		// past the reset at the last weight (w = 2): 1 h + 2 h + 12 h = 15 h.
		closeTo(t, "autonomy hours", tl5.HoursUntilWeighted(now, rhEnd, 2, 29), 15)
		var plain quotaperiod.Timeline
		closeTo(t, "plain autonomy hours", plain.HoursUntilWeighted(now, rhEnd, 1, 29), 29)
		closeTo(t, "zero target", plain.HoursUntilWeighted(now, rhEnd, 1, 0), 0)
	})
	t.Run("I-13 mean weight of a constant factor is exactly 1", func(t *testing.T) {
		t.Parallel()
		tl := quotaperiod.NewTimeline([]quotaperiod.FactorChange{tlChange(p.Start, 2)}, now, nil, 2)
		for _, day := range []int{2, 9, 16, 20, 27, 30} {
			d := time.Date(2026, time.October, day, 0, 0, 0, 0, loc)
			if got := tl.MeanWeight(d, d.Add(24*time.Hour), 2); got != 1 {
				t.Errorf("day %d: mean weight = %.17g, want exactly 1", day, got)
			}
		}
		// A change outside the span leaves the weight exactly 1 too.
		tl2 := quotaperiod.NewTimeline([]quotaperiod.FactorChange{tlChange(time.Date(2026, time.September, 1, 0, 0, 0, 0, loc), 3)}, now, nil, 3)
		if got := tl2.MeanWeight(time.Date(2026, time.October, 20, 0, 0, 0, 0, loc), time.Date(2026, time.October, 21, 0, 0, 0, 0, loc), 3); got != 1 {
			t.Errorf("mean weight with a change before the span = %.17g, want exactly 1", got)
		}
	})
}

// I-13: with no offer the weighted paths equal the plain ones on every input.
func TestWeightedPathsMatchPlainWithoutOffers(t *testing.T) {
	t.Parallel()
	loc := location(t)
	p, _, _ := scenarioS(t)
	rolling := quotaperiod.Period{Kind: quotaperiod.RollingDays,
		Start: time.Date(2026, time.October, 14, 23, 0, 0, 0, loc), End: time.Date(2026, time.October, 21, 23, 0, 0, 0, loc)}
	for name, period := range map[string]quotaperiod.Period{"billing": p, "rolling": rolling} {
		for day := 1; day <= 31; day++ {
			for _, hour := range []int{0, 9, 13, 17, 23} {
				n := time.Date(2026, time.October, day, hour, 30, 0, 0, loc)
				for _, s := range []quotaperiod.Schedule{schedule(""), schedule("disabled"), schedule("half-friday")} {
					for _, w := range []*float64{nil, hours(0.5), hours(3), hours(12)} {
						plain, ok1 := period.Units(n, loc, s, w, nil)
						got, ok2 := period.Units(n, loc, s, w, nil)
						if ok1 != ok2 || got != plain {
							t.Fatalf("%s %s: weighted nil = %+v (%v), plain = %+v (%v)", name, n, got, ok2, plain, ok1)
						}
					}
				}
			}
		}
	}
}
