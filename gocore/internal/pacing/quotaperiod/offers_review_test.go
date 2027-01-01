package quotaperiod_test

import (
	"math"
	"math/rand"
	"testing"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/pacing/quotaperiod"
)

// The review of #546 on the offer timeline of docs/PACING.md §3.19: today's
// remaining part (D-3.37), the timeline at now (D-3.36), the autonomy past the
// reset (D-3.39) and the invariants over random change points during today.

// OF-3 review (point 2, D-3.37): R' is the rest of today at the mean weight over [now, end
// of today's part inside the window] plus the weighted days after it, not
// U' − e'. Repro: last day of the window, 7.5 of 8 h worked at 10:00, an offer
// starts at 11:00: R' = (1 − 0.9375) × mean([10:00, 24:00)) = (1/16) × 27/14.
func TestRemainingPartOfTodayIsWeightedFromNow(t *testing.T) {
	t.Parallel()
	loc := location(t)
	// Billing cycle [2026-10-01, 2026-10-21): today Tue 10-20 is the last day.
	p := quotaperiod.Period{Kind: quotaperiod.BillingCycle,
		Start: time.Date(2026, time.October, 1, 0, 0, 0, 0, loc),
		End:   time.Date(2026, time.October, 21, 0, 0, 0, 0, loc)}
	now := time.Date(2026, time.October, 20, 10, 0, 0, 0, loc)
	offerStart := time.Date(2026, time.October, 20, 11, 0, 0, 0, loc)
	tl := quotaperiod.NewTimeline(nil, now, []quotaperiod.FactorChange{tlChange(offerStart, 2)}, 1)
	weight := tl.Weight(p.Start, p.End, 1)
	if weight == nil {
		t.Fatal("a change during today must give a weight")
	}
	got, ok := p.Units(now, loc, schedule(""), hours(7.5), weight)
	if !ok {
		t.Fatal("no weighted units")
	}
	// e = 7.5/8 = 0.9375; the rest of today [10:00, 24:00) is 1 h at w = 1 and
	// 13 h at w = 1/2 (the offer starts at 11:00, f0 = 1): mean = 15/28.
	// R' = (1 − 0.9375) × 15/28 = 15/448.
	closeTo(t, "R'", got.Remaining, 0.0625*15.0/28.0)
	// U' stays the whole-day mean: (11 × 1 + 13 × 0.5)/24 = 35/48.
	closeTo(t, "U'", got.FromToday, 35.0/48)
	// e' uses the mean over [day start, now]: w = 1 there, so e' = e.
	closeTo(t, "e'", got.TodayElapsed, 0.9375)
	// N' = E' + R' (I-15), exactly.
	if got.Elapsed+got.Remaining != got.Total {
		t.Errorf("I-15: E' + R' = %.17g, N' = %.17g", got.Elapsed+got.Remaining, got.Total)
	}
	closeTo(t, "E'", got.Elapsed, 13.9375)
	closeTo(t, "N'", got.Total, 13.9375+0.0625*15.0/28.0)
	// The real units are untouched.
	plain := units(t, p, now, loc, schedule(""), hours(7.5))
	closeTo(t, "R", plain.Remaining, 0.0625)
	closeTo(t, "N", plain.Total, 14)
}

// OF-15 (point 3, D-3.36): on a stale read, or after a manual offer added between two
// reads, f0 comes from the offers in hand while the recorded past says another
// factor: the timeline holds f0 from now on. Repro: f0 = 2, nothing recorded,
// offer until 10-25 — the weight of the next hour is 1 (f = 2 in force), not 2.
func TestTimelineHoldsF0FromNowOn(t *testing.T) {
	t.Parallel()
	loc := location(t)
	now := time.Date(2026, time.October, 20, 10, 0, 0, 0, loc)
	offerEnd := time.Date(2026, time.October, 25, 0, 0, 0, 0, loc)
	tl := quotaperiod.NewTimeline(nil, now, []quotaperiod.FactorChange{tlChange(offerEnd, 1)}, 2)
	// f0 = 2 from the offers in hand, but the empty recorded past says 1 at now.
	closeTo(t, "weight of the next hour", tl.MeanWeight(now, now.Add(time.Hour), 2), 1)
	closeTo(t, "f just after now", tl.FactorAt(now.Add(30*time.Minute)), 2)
	closeTo(t, "f at the offer end", tl.FactorAt(offerEnd), 1)
	// With f0 = 1 and an offer that starts only at 10-25, nothing changes: the
	// next hour is at f = 1, w = 1.
	tl1 := quotaperiod.NewTimeline(nil, now, []quotaperiod.FactorChange{tlChange(offerEnd, 2)}, 1)
	closeTo(t, "weight of the next hour, f0 = 1", tl1.MeanWeight(now, now.Add(time.Hour), 1), 1)
}

// OF-17 (point 6, D-3.39): the autonomy walk stops at the reset — after the last part
// inside the window it is the closed form at the last weight just before the
// reset, never +Inf, and for a billing cycle the day of the reset does not
// count (W truncates to midnight, like RunOutDay).
func TestAutonomyPastTheReset(t *testing.T) {
	t.Parallel()
	loc := location(t)
	p, now, _ := scenarioS(t)
	offerEnd := time.Date(2026, time.October, 23, 0, 0, 0, 0, loc)
	tl := quotaperiod.NewTimeline([]quotaperiod.FactorChange{tlChange(p.Start, 2)}, now,
		[]quotaperiod.FactorChange{tlChange(offerEnd, 1)}, 2)
	worked := hours(3)

	t.Run("the walk stops at the reset, closed form at the last weight", func(t *testing.T) {
		t.Parallel()
		// A target beyond the weighted units of the window: the offer ends at
		// the reset, so the last weight before it is w = 1 and a = target.
		resetEnd := quotaperiod.Period{Kind: quotaperiod.BillingCycle, Start: p.Start, End: offerEnd}
		tlEnd := quotaperiod.NewTimeline([]quotaperiod.FactorChange{tlChange(p.Start, 2)}, now,
			[]quotaperiod.FactorChange{tlChange(offerEnd, 1)}, 2)
		closeTo(t, "a with the offer ending exactly at the reset", resetEnd.AutonomyUnits(now, loc, schedule(""), worked, tlEnd, 2, 100), 100)
		// The same, through the hours of a rolling-hours window.
		rh := quotaperiod.Period{Kind: quotaperiod.RollingHours,
			Start: time.Date(2026, time.October, 20, 8, 0, 0, 0, loc), End: time.Date(2026, time.October, 20, 13, 0, 0, 0, loc)}
		tlRH := quotaperiod.NewTimeline([]quotaperiod.FactorChange{tlChange(rh.Start, 2)}, now,
			[]quotaperiod.FactorChange{tlChange(rh.End, 1)}, 2)
		closeTo(t, "hours until, offer ending at the reset", tlRH.HoursUntilWeighted(now, rh.End, 2, 40), 40)
	})
	t.Run("a schedule with every day off is finite", func(t *testing.T) {
		t.Parallel()
		off := quotaperiod.Schedule{Enabled: true, Days: [7]float64{}, HoursPerDay: 8}
		a := p.AutonomyUnits(now, loc, off, nil, tl, 2, 10.75)
		if math.IsInf(a, 0) || math.IsNaN(a) {
			t.Fatalf("a = %v, must be finite (it goes into the JSON)", a)
		}
		// No working day left: the closed form at the last weight w = 2.
		closeTo(t, "a", a, 10.75/2)
	})
	t.Run("a billing reset at 15:00 does not count its day", func(t *testing.T) {
		t.Parallel()
		// The reset day 10-21 weighs nothing when the reset is at 15:00, exactly
		// as when it is at midnight.
		midDay := quotaperiod.Period{Kind: quotaperiod.BillingCycle, Start: p.Start,
			End: time.Date(2026, time.October, 21, 15, 0, 0, 0, loc)}
		midnight := quotaperiod.Period{Kind: quotaperiod.BillingCycle, Start: p.Start,
			End: time.Date(2026, time.October, 21, 0, 0, 0, 0, loc)}
		tlMid := quotaperiod.NewTimeline([]quotaperiod.FactorChange{tlChange(p.Start, 2)}, now,
			[]quotaperiod.FactorChange{tlChange(time.Date(2026, time.October, 20, 12, 0, 0, 0, loc), 1)}, 2)
		aMid := midDay.AutonomyUnits(now, loc, schedule(""), worked, tlMid, 2, 10)
		aNight := midnight.AutonomyUnits(now, loc, schedule(""), worked, tlMid, 2, 10)
		if aMid != aNight {
			t.Errorf("reset at 15:00: a = %.17g, at midnight: %.17g", aMid, aNight)
		}
		if math.IsInf(aMid, 0) {
			t.Errorf("a = +Inf")
		}
	})
}

// I-15 bounds (point 8): over random change points during today, with the schedule
// enabled, the weighted units satisfy E' + R' = N' exactly and 0 ≤ R' ≤ N'.
func TestWeightedUnitsInvariantsDuringToday(t *testing.T) {
	t.Parallel()
	loc := location(t)
	p, _, _ := scenarioS(t)
	rng := rand.New(rand.NewSource(546))
	for i := 0; i < 200; i++ {
		now := time.Date(2026, time.October, 20, 0, 0, 0, 0, loc).Add(time.Duration(rng.Intn(24*60)) * time.Minute)
		var future []quotaperiod.FactorChange
		for n := 1 + rng.Intn(3); n > 0; n-- {
			at := time.Date(2026, time.October, 20, 0, 0, 0, 0, loc).Add(time.Duration(rng.Intn(24*60)) * time.Minute)
			future = append(future, tlChange(at, []float64{2, 3, 4}[rng.Intn(3)]))
		}
		f0 := []float64{1, 2, 3}[rng.Intn(3)]
		tl := quotaperiod.NewTimeline(nil, now, future, f0)
		weight := tl.Weight(p.Start, p.End, f0)
		if weight == nil {
			continue // no change inside the window: the plain path
		}
		worked := hours(float64(rng.Intn(13)))
		got, ok := p.Units(now, loc, schedule(""), worked, weight)
		if !ok {
			t.Fatal("no weighted units")
		}
		if got.Elapsed+got.Remaining != got.Total {
			t.Fatalf("I-15: E' + R' = %.17g, N' = %.17g (now %v, changes %+v)", got.Elapsed+got.Remaining, got.Total, now, future)
		}
		if got.Remaining < 0 || got.Remaining > got.Total {
			t.Fatalf("0 <= R' <= N': R' = %.17g, N' = %.17g (now %v, changes %+v)", got.Remaining, got.Total, now, future)
		}
		if got.FromToday < 0 {
			t.Fatalf("U' = %.17g < 0", got.FromToday)
		}
	}
}
