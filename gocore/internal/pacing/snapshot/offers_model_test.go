package snapshot_test

import (
	"fmt"
	"math"
	"math/rand"
	"reflect"
	"testing"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/pacing/history"
	"github.com/suppressio/aipermiler/gocore/internal/pacing/outlook"
	"github.com/suppressio/aipermiler/gocore/internal/pacing/pace"
	"github.com/suppressio/aipermiler/gocore/internal/pacing/quotaperiod"
	"github.com/suppressio/aipermiler/gocore/internal/pacing/snapshot"
	"github.com/suppressio/aipermiler/gocore/internal/usage"
)

// The offer-aware pacing of docs/PACING.md §3.19, end to end on the example rows
// OF-1..OF-13 of that section, on scenario S: billing cycle [2026-10-01,
// 2026-11-01), Monday-Friday 8 h, now Tuesday 2026-10-20 10:00 local, unless
// the row says otherwise. "No offer" is the same input without the offer, the
// work and the recorded factor changes.

// offer2x is the provider offer of the rows: factor 2 on "monthly".
func offer2x(startsAt, endsAt *time.Time) []usage.Offer {
	return []usage.Offer{{Label: "2x", Factor: 2, Windows: []string{"monthly"}, Source: usage.OfferProvider, StartsAt: startsAt, EndsAt: endsAt}}
}

func offerOn(window string, startsAt, endsAt *time.Time) []usage.Offer {
	return []usage.Offer{{Label: "promo", Factor: 2, Windows: []string{window}, Source: usage.OfferProvider, StartsAt: startsAt, EndsAt: endsAt}}
}

func chg(at time.Time, factor float64) quotaperiod.FactorChange {
	return quotaperiod.FactorChange{At: at, Factor: factor}
}

func reading(at time.Time, used, factor float64) history.Reading {
	r := history.Reading{At: at, Used: used}
	if factor != 1 {
		r.Factor = &factor
	}
	return r
}

// weekdayPoints builds the daily points of the working days of October 2026
// before the given day, each with delta 4 pp (and the given work), ending at
// used 52.
func weekdayPoints(t *testing.T, loc *time.Location, before time.Time, work float64) []history.DailyPoint {
	t.Helper()
	var points []history.DailyPoint
	used := 52.0
	for d := before; d.After(time.Date(2026, time.October, 1, 0, 0, 0, 0, loc).Add(-24 * time.Hour)); d = d.Add(-24 * time.Hour) {
		day := startOfDay(d, loc)
		if day.Weekday() == time.Saturday || day.Weekday() == time.Sunday {
			continue
		}
		if day.Before(time.Date(2026, time.October, 1, 0, 0, 0, 0, loc)) {
			continue
		}
		p := history.DailyPoint{Day: day, Used: used, DayStartUsed: used - 4}
		if work != 0 {
			p.Work = ptr(work)
		}
		points = append([]history.DailyPoint{p}, points...)
		used -= 4
	}
	return points
}

// ofOne is the OF-1 input: 2x offer until Fri 2026-10-23 00:00, 13 past working
// days with delta 4 pp (work 8), x₀ = 52, x, samples from 07:00.
func ofOne(t *testing.T, x float64, offers []usage.Offer, factorChanges []quotaperiod.FactorChange) snapshot.Input {
	t.Helper()
	now := at(t, time.October, 20, 10, 0)
	in := scenario(t, now, x)
	loc := rome(t)
	points := weekdayPoints(t, loc, now, 8)
	points = append(points, history.DailyPoint{Day: startOfDay(now, loc), Used: x, DayStartUsed: 52, Work: ptr(2 * (x - 52))})
	in.History["monthly"] = history.State{
		DailyUsage:    points,
		RecentSamples: []history.Reading{reading(at(t, time.October, 20, 7, 0), 52, 2), reading(at(t, time.October, 20, 9, 0), 53, 2)},
		FactorChanges: factorChanges,
	}
	in.Response.Offers = offers
	return in
}

// OF-1 (and OU-10, and the base of OF-13): a 2x offer that ends before the
// reset. The weighted units are N' = 28, E' = 13.375, R' = 14.625, U' = 15; the
// projection turns the work back with each remaining unit's own factor, so the
// offer's end makes it jump to 115.87 where the plain one reads 91.31.
func TestOfferEndsBeforeReset(t *testing.T) {
	t.Parallel()
	offerEnd := at(t, time.October, 23, 0, 0)
	periodStart := at(t, time.October, 1, 0, 0)

	t.Run("OF-1 with the offer", func(t *testing.T) {
		t.Parallel()
		in := ofOne(t, 56, offer2x(nil, &offerEnd), []quotaperiod.FactorChange{chg(periodStart, 2)})
		w := build(t, in)
		// The real units stay what they are (shown, preliminary, quarters).
		exact(t, "N", w.Units.Total, 22)
		exact(t, "E", w.Units.Elapsed, 13.375)
		exact(t, "R", w.Units.Remaining, 8.625)
		// The formulas use the weighted ones (D-3.39).
		exact(t, "q", w.Redistribution.PerUnit, 44.0/15) // rem / U', U' = 15
		exact(t, "s", w.Redistribution.EvenShare, 25.0/7)
		exact(t, "U shown", w.Redistribution.Units, 9) // the real U: a number of working units (#546 review)
		exact(t, "B", w.TodayBudget, 48.0/15)
		exact(t, "C", w.Ceiling, 44.0/117)
		exact(t, "T", w.Target, 44.0/117)
		exact(t, "x*", w.IdealUsed, 100*13.375/28)
		exact(t, "v", w.InstantPace, 3) // (56-53) x 2/2 over 1 h
		// D-3.38: X' = 56 + sum over the points of (work/f0 - rawDelta) = 56, every term 0; p_r = 4.
		pWant := (56.0/13.375 + 4) / 2 // X' = 56, p_r = 4
		exact(t, "p", w.Summary.Pace, pWant)
		exact(t, "proj", w.Summary.Projection, 56+pWant*(117.0/8))
		target := 44 / pWant
		exact(t, "a", w.Summary.Autonomy, 6.625+(target-10.625)/2)
		verdict(t, w, outlook.Behind) // rho = 308/375 = 0.821
		// OU-10 / OF-11: the over-use appears because of the offer.
		if w.Overuse == nil || w.Overuse.Step != 0 {
			t.Fatalf("over-use = %+v, want step 0 at proj %v", w.Overuse, w.Summary.Projection)
		}
		exact(t, "Π", w.Overuse.Projection, w.Summary.Projection)
		if !w.RunsOutAt.Equal(at(t, time.October, 29, 0, 0)) {
			t.Errorf("runs out at %v, want Fri 2026-10-29", w.RunsOutAt)
		}
		if w.Underuse != nil {
			t.Errorf("under-use %+v", w.Underuse)
		}
		if w.PaceAlert {
			t.Error("pace alert at used_today 4 < 1.5 x 3.2")
		}
	})
	t.Run("OF-1 without the offer", func(t *testing.T) {
		t.Parallel()
		in := ofOne(t, 56, nil, nil)
		// strip the work and the factors: no offer, byte-identical history
		state := in.History["monthly"]
		for i := range state.DailyUsage {
			state.DailyUsage[i].Work = nil
		}
		for i := range state.RecentSamples {
			state.RecentSamples[i].Factor = nil
		}
		in.History["monthly"] = state
		w := build(t, in)
		// D-3.38: X' = 56 + sum over the points of (work/f0 - rawDelta) = 56, every term 0; p_r = 4.
		pWant := (56.0/13.375 + 4) / 2
		exact(t, "proj", w.Summary.Projection, 56+pWant*(69.0/8)) // 91.31
		exact(t, "B", w.TodayBudget, 48.0/9)
		exact(t, "a", w.Summary.Autonomy, 44/pWant) // 10.75 > R
		if w.Overuse != nil {
			t.Errorf("over-use %+v without the offer", w.Overuse)
		}
	})
	t.Run("OF-13 B-17 today's pace alert appears because of the offer", func(t *testing.T) {
		t.Parallel()
		in := ofOne(t, 57, offer2x(nil, &offerEnd), []quotaperiod.FactorChange{chg(periodStart, 2)})
		w := build(t, in)
		exact(t, "B", w.TodayBudget, 48.0/15)
		exact(t, "used today", w.UsedToday, 5)
		if !w.PaceAlert {
			t.Error("no pace alert: 5 > 1.5 x 3.2 = 4.8")
		}
		plain := ofOne(t, 57, nil, nil)
		state := plain.History["monthly"]
		for i := range state.DailyUsage {
			state.DailyUsage[i].Work = nil
		}
		for i := range state.RecentSamples {
			state.RecentSamples[i].Factor = nil
		}
		plain.History["monthly"] = state
		wp := build(t, plain)
		exact(t, "B without the offer", wp.TodayBudget, 48.0/9)
		if wp.PaceAlert {
			t.Error("pace alert without the offer: 5 < 1.5 x 5.33")
		}
	})
}

// OF-2: an offer that starts mid-window (Thu 2026-10-15). The days before it
// were consumed at factor 1, so their work in today's pp is half their delta:
// X' = 42 and the projection reads 98.44 where the plain one reads 108.15.
func TestOfferStartsMidWindow(t *testing.T) {
	t.Parallel()
	loc := rome(t)
	now := at(t, time.October, 20, 10, 0)
	offerStart := at(t, time.October, 15, 0, 0)

	buildWith := func(offers []usage.Offer, changes []quotaperiod.FactorChange, withWork bool) snapshot.WindowSnapshot {
		in := scenario(t, now, 72)
		// 10 working days before 10-15 with delta 6 (no work), then 10-15/16/19
		// with delta 3 (work 6), today delta 3.
		var points []history.DailyPoint
		used := 0.0
		for _, d := range []int{1, 2, 5, 6, 7, 8, 9, 12, 13, 14} {
			used += 6
			points = append(points, history.DailyPoint{Day: startOfDay(at(t, time.October, d, 0, 0), loc), Used: used, DayStartUsed: used - 6})
		}
		for _, d := range []int{15, 16, 19} {
			used += 3
			p := history.DailyPoint{Day: startOfDay(at(t, time.October, d, 0, 0), loc), Used: used, DayStartUsed: used - 3}
			if withWork {
				p.Work = ptr(6.0)
			}
			points = append(points, p)
		}
		today := history.DailyPoint{Day: startOfDay(now, loc), Used: 72, DayStartUsed: 69}
		if withWork {
			today.Work = ptr(6.0)
		}
		points = append(points, today)
		in.History["monthly"] = history.State{
			DailyUsage:    points,
			RecentSamples: []history.Reading{reading(at(t, time.October, 20, 7, 0), 69, 2), reading(at(t, time.October, 20, 9, 0), 70.5, 2)},
			FactorChanges: changes,
		}
		in.Response.Offers = offers
		return build(t, in)
	}

	t.Run("OF-2 with the offer", func(t *testing.T) {
		t.Parallel()
		w := buildWith(offer2x(&offerStart, nil), []quotaperiod.FactorChange{chg(offerStart, 2)}, true)
		exact(t, "q", w.Redistribution.PerUnit, 28.0/9) // U' = U = 9 here
		exact(t, "s", w.Redistribution.EvenShare, 100.0/32)
		exact(t, "x*", w.IdealUsed, 100*23.375/32)
		exact(t, "B", w.TodayBudget, 31.0/9)
		pWant := (42.0/13.375 + 3) / 2 // X' = 72 - 56/2 = 42, p_r = 3
		exact(t, "p", w.Summary.Pace, pWant)
		exact(t, "proj", w.Summary.Projection, 72+pWant*8.625) // 98.44
		if w.Overuse != nil {
			t.Errorf("over-use %+v at proj 98.44", w.Overuse)
		}
		verdict(t, w, outlook.OnTrack)              // rho = 0.996
		exact(t, "a", w.Summary.Autonomy, 28/pWant) // > R = 8.625, no run-out
	})
	t.Run("OF-2 without the offer", func(t *testing.T) {
		t.Parallel()
		w := buildWith(nil, nil, false)
		pWant := (72.0/13.375 + 3) / 2
		exact(t, "proj", w.Summary.Projection, 72+pWant*8.625) // 108.15
		exact(t, "B", w.TodayBudget, 31.0/9)
	})
}

// OF-3: an offer ending during today (14:00). U' and u'(today) use the mean
// over the whole of today, so today's budget is the same before and after
// that moment.
func TestOfferEndsDuringToday(t *testing.T) {
	t.Parallel()
	loc := rome(t)
	periodStart := at(t, time.October, 1, 0, 0)
	offerEnd := at(t, time.October, 20, 14, 0)

	buildAt := func(now time.Time, x float64) snapshot.WindowSnapshot {
		in := scenario(t, now, x)
		points := weekdayPoints(t, loc, now, 8)
		points = append(points, history.DailyPoint{Day: startOfDay(now, loc), Used: x, DayStartUsed: 60, Work: ptr(2 * (x - 60))})
		in.History["monthly"] = history.State{
			DailyUsage:    points,
			RecentSamples: []history.Reading{reading(at(t, time.October, 20, 7, 0), 60, 2), reading(at(t, time.October, 20, 9, 0), 61, 2)},
			FactorChanges: []quotaperiod.FactorChange{chg(periodStart, 2), chg(offerEnd, 1)},
		}
		in.Response.Offers = offer2x(nil, &offerEnd)
		return build(t, in)
	}

	t.Run("OF-3 at 10:00 (f0 = 2)", func(t *testing.T) {
		t.Parallel()
		w := buildAt(at(t, time.October, 20, 10, 0), 62)
		slot := slotOn(t, w, startOfDay(at(t, time.October, 20, 0, 0), loc))
		// DayUnit is the real unit of the day; FullShare carries the weight, so
		// FullShare x DayUnit = s x u'(today) with u'(today) = 17/12 (D-3.23).
		exact(t, "dayUnit", slot.DayUnit, 1)
		nPrime := 1705.0 / 56 // E' = 107/8, R' = 239/14
		exact(t, "fullShare", slot.FullShare, 100.0/nPrime*17.0/12)
		exact(t, "fullShare x dayUnit = s x u'(today)", slot.FullShare*slot.DayUnit, 100.0/nPrime*17.0/12)
		exact(t, "q", w.Redistribution.PerUnit, 38*12.0/209) // rem / U', U' = 209/12
		exact(t, "U shown", w.Redistribution.Units, 9)       // the real U
		exact(t, "B", w.TodayBudget, 40*17.0/209)
	})
	t.Run("OF-3 at 15:00 (f0 = 1)", func(t *testing.T) {
		t.Parallel()
		w := buildAt(at(t, time.October, 20, 15, 0), 64)
		slot := slotOn(t, w, startOfDay(at(t, time.October, 20, 0, 0), loc))
		exact(t, "dayUnit", slot.DayUnit, 1)
		nPrime := 451.0 / 30                                        // E' = 13/2 + 8/15 = 211/30, R' = 8
		exact(t, "fullShare", slot.FullShare, 100.0/nPrime*17.0/24) // u'(today) = 17/24
		exact(t, "q", w.Redistribution.PerUnit, 36*24.0/209)        // U' = 209/24
		exact(t, "U shown", w.Redistribution.Units, 9)
		exact(t, "B", w.TodayBudget, 40*17.0/209) // the same budget as at 10:00
	})
}

// OF-4: a rolling-days window with a 2x offer ending before the reset (Fri
// 10-16 00:00). The past hours count half, the remaining ones full.
func TestOfferOnRollingDays(t *testing.T) {
	t.Parallel()
	loc := rome(t)
	now := at(t, time.October, 17, 18, 38)
	windowStart := at(t, time.October, 14, 23, 0)
	offerEnd := at(t, time.October, 16, 0, 0)

	buildWith := func(offers []usage.Offer, changes []quotaperiod.FactorChange, withWork bool) snapshot.Input {
		in := scenario(t, now, 30)
		in.Settings.Schedule = quotaperiod.Schedule{Enabled: false, Days: weekdays().Days, HoursPerDay: 8}
		in.Response.Windows[0] = snapshot.Window{ID: "weekly", Kind: quotaperiod.RollingDays, Length: 7, Unit: pace.Percentage, Used: 30,
			ResetsAt: at(t, time.October, 21, 23, 0)}
		in.Response.Offers = nil
		points := []history.DailyPoint{
			{Day: startOfDay(at(t, time.October, 14, 0, 0), loc), Used: 0, DayStartUsed: 0},
			{Day: startOfDay(at(t, time.October, 15, 0, 0), loc), Used: 6, DayStartUsed: 0},
			{Day: startOfDay(at(t, time.October, 16, 0, 0), loc), Used: 10, DayStartUsed: 6},
			{Day: startOfDay(now, loc), Used: 30, DayStartUsed: 10},
		}
		if withWork {
			points[1].Work = ptr(12.0)
		}
		in.History["weekly"] = history.State{DailyUsage: points, FactorChanges: changes}
		in.Response.Offers = offers
		return in
	}

	t.Run("OF-4 with the offer", func(t *testing.T) {
		t.Parallel()
		in := buildWith(offerOn("weekly", &windowStart, &offerEnd), []quotaperiod.FactorChange{chg(windowStart, 2), chg(offerEnd, 1)}, true)
		w := build(t, in)
		// The real units are the T-15 ones.
		exact(t, "N", w.Units.Total, 7)
		exact(t, "E", w.Units.Elapsed, 4058.0/1440)
		exact(t, "R", w.Units.Remaining, 6022.0/1440)
		exact(t, "U", w.Units.FromToday, 119.0/24)
		// The weighted ones drive the formulas: N' = 155.5/24, E' = 3308/1440.
		exact(t, "s", w.Redistribution.EvenShare, 4800.0/311)
		exact(t, "q", w.Redistribution.PerUnit, 70*24.0/119)
		exact(t, "x*", w.IdealUsed, 100*3308.0/9330)
		exact(t, "B", w.TodayBudget, 90*24.0/119)
		pWant := (36*1440.0/4058 + 384.0/49) / 2 // X' = 30 + 6, p_r = 384/49
		exact(t, "p", w.Summary.Pace, pWant)
		exact(t, "proj", w.Summary.Projection, 30+pWant*(6022.0/1440)) // 73.10
	})
	t.Run("OF-4 without the offer", func(t *testing.T) {
		t.Parallel()
		w := build(t, buildWith(nil, nil, false))
		pWant := (30*1440.0/4058 + 240.0/49) / 2
		exact(t, "proj", w.Summary.Projection, 30+pWant*(6022.0/1440)) // 62.50
		exact(t, "B", w.TodayBudget, 90*24.0/119)                      // the same: U' = U here
	})
}

// OF-5: a rolling-hours window with the offer's end inside it (11:00). The hours
// are weighted: 7 of the window, 2 gone, 5 left.
func TestOfferOnRollingHours(t *testing.T) {
	t.Parallel()
	now := at(t, time.October, 20, 10, 0)
	start := at(t, time.October, 20, 8, 0)
	end := at(t, time.October, 20, 13, 0)
	offerEnd := at(t, time.October, 20, 11, 0)

	buildWith := func(offers []usage.Offer, changes []quotaperiod.FactorChange, withFactor bool) snapshot.WindowSnapshot {
		in := scenario(t, now, 42)
		in.Response.Windows[0] = snapshot.Window{ID: "five_hour", Kind: quotaperiod.RollingHours, Length: 5, Unit: pace.Percentage, Used: 42, ResetsAt: end}
		f := 1.0
		if withFactor {
			f = 2
		}
		in.History["five_hour"] = history.State{
			RecentSamples: []history.Reading{reading(at(t, time.October, 20, 9, 0), 40, f)},
			FactorChanges: changes,
		}
		in.Response.Offers = offers
		return build(t, in)
	}

	t.Run("OF-5 with the offer", func(t *testing.T) {
		t.Parallel()
		w := buildWith(offerOn("five_hour", &start, &offerEnd), []quotaperiod.FactorChange{chg(start, 2), chg(offerEnd, 1)}, true)
		if w.Hourly == nil {
			t.Fatal("no hourly outlook")
		}
		exact(t, "hoursLeft", w.Hourly.HoursLeft, 3)                    // real
		exact(t, "v", w.InstantPace, 2)                                 // (42-40) x 2/2 over 1 h
		exact(t, "projectedAtReset", w.Hourly.ProjectedAtReset, 42+2*5) // weighted hours left = 5
		exact(t, "autonomyHours", w.Hourly.AutonomyHours, 15)           // walking the weights past the reset
		exact(t, "x*", w.IdealUsed, 200.0/7)                            // weighted hours gone / window = 2/7
		exact(t, "C", w.Ceiling, 58.0/5)
		exact(t, "T", w.Target, 58.0/5) // min(11.6, 100/7)
		verdict(t, w, outlook.OnTrack)  // projected 52
		if w.Overuse != nil {
			t.Errorf("over-use %+v", w.Overuse)
		}
	})
	t.Run("OF-5 without the offer", func(t *testing.T) {
		t.Parallel()
		w := buildWith(nil, nil, false)
		exact(t, "projectedAtReset", w.Hourly.ProjectedAtReset, 42+2*3)
		exact(t, "autonomyHours", w.Hourly.AutonomyHours, 29)
		exact(t, "x*", w.IdealUsed, 40)
		exact(t, "T", w.Target, 58.0/3)
	})
}

// OF-6: two windows with different factors — each reads its own.
func TestOfferOnOneOfTwoWindows(t *testing.T) {
	t.Parallel()
	loc := rome(t)
	now := at(t, time.October, 20, 10, 0)
	offerEnd := at(t, time.October, 23, 0, 0)
	periodStart := at(t, time.October, 1, 0, 0)

	base := func(offers []usage.Offer) snapshot.Input {
		in := ofOne(t, 56, offers, []quotaperiod.FactorChange{chg(periodStart, 2)})
		in.Response.Windows = append(in.Response.Windows, snapshot.Window{
			ID: "weekly", Kind: quotaperiod.RollingDays, Length: 7, Unit: pace.Percentage, Used: 40,
			ResetsAt: at(t, time.October, 21, 23, 0),
		})
		in.History["weekly"] = history.State{DailyUsage: []history.DailyPoint{
			{Day: startOfDay(at(t, time.October, 15, 0, 0), loc), Used: 12, DayStartUsed: 0},
			{Day: startOfDay(at(t, time.October, 16, 0, 0), loc), Used: 20, DayStartUsed: 12},
			{Day: startOfDay(at(t, time.October, 19, 0, 0), loc), Used: 34, DayStartUsed: 20},
			{Day: startOfDay(now, loc), Used: 40, DayStartUsed: 34},
		}}
		if offers == nil {
			state := in.History["monthly"]
			for i := range state.DailyUsage {
				state.DailyUsage[i].Work = nil
			}
			for i := range state.RecentSamples {
				state.RecentSamples[i].Factor = nil
			}
			state.FactorChanges = nil
			in.History["monthly"] = state
		}
		return in
	}

	t.Run("OF-6 the offered window is weighted, the other is not", func(t *testing.T) {
		t.Parallel()
		withOffer := snapshot.Build(base(offer2x(nil, &offerEnd)))
		without := snapshot.Build(base(nil))
		// D-3.38: X' = 56 + sum over the points of (work/f0 - rawDelta) = 56, every term 0; p_r = 4.
		pWant := (56.0/13.375 + 4) / 2
		exact(t, "monthly proj", withOffer.Account.Windows[0].Summary.Projection, 56+pWant*(117.0/8))
		exact(t, "monthly proj without", without.Account.Windows[0].Summary.Projection, 56+pWant*(69.0/8))
		// The weekly window is identical in the two builds: it has no offer.
		if !reflect.DeepEqual(withOffer.Account.Windows[1], without.Account.Windows[1]) {
			t.Errorf("weekly window differs with the monthly offer:\n%+v\n%+v", withOffer.Account.Windows[1], without.Account.Windows[1])
		}
		exact(t, "weekly N", withOffer.Account.Windows[1].Units.Total, 5)
	})
}

// I-14 / OF-7: an offer of one factor over the whole window changes nothing —
// every field of the snapshot equals the no-offer build with the same
// percentages (history work = factor × delta).
func TestWholeWindowOfferChangesNothing(t *testing.T) {
	t.Parallel()
	periodStart := at(t, time.October, 1, 0, 0)
	offerStart := at(t, time.September, 30, 0, 0)
	offerEnd := at(t, time.November, 2, 0, 0)

	withOffer := ofOne(t, 56, offer2x(&offerStart, &offerEnd), []quotaperiod.FactorChange{chg(periodStart, 2)})
	without := ofOne(t, 56, nil, nil)
	state := without.History["monthly"]
	for i := range state.DailyUsage {
		state.DailyUsage[i].Work = nil
	}
	for i := range state.RecentSamples {
		state.RecentSamples[i].Factor = nil
	}
	without.History["monthly"] = state

	got := build(t, withOffer)
	want := build(t, without)
	got.Offer = nil // the offer mark (#548) is metadata, not a pacing quantity (I-14)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("I-14: the whole-window offer changed the snapshot:\n got %+v\nwant %+v", got, want)
	}
	verdict(t, got, want.Judgement.Verdict)
	exact(t, "N'", got.Units.Total, 22) // N' = N
	exact(t, "proj", got.Summary.Projection, want.Summary.Projection)
}

// I-13: a factor of 1 (an offer that changes nothing) is bit-identical to no
// offer, in the snapshot and in the history.
func TestFactorOneOfferIsBitIdentical(t *testing.T) {
	t.Parallel()
	end := at(t, time.October, 23, 0, 0)
	factor1 := []usage.Offer{{Label: "1x", Factor: 1, Windows: []string{"monthly"}, Source: usage.OfferProvider, EndsAt: &end}}

	strip := func(in snapshot.Input) snapshot.Input {
		state := in.History["monthly"]
		for i := range state.DailyUsage {
			state.DailyUsage[i].Work = nil
		}
		for i := range state.RecentSamples {
			state.RecentSamples[i].Factor = nil
		}
		state.FactorChanges = nil
		in.History["monthly"] = state
		return in
	}
	with := strip(ofOne(t, 56, factor1, nil))
	without := strip(ofOne(t, 56, nil, nil))

	resWith := snapshot.Build(with)
	resWithout := snapshot.Build(without)
	// The offer mark (#548) is metadata, not a pacing quantity: I-13 compares the quantities.
	for i := range resWith.Account.Windows {
		resWith.Account.Windows[i].Offer = nil
	}
	if !reflect.DeepEqual(resWith.Account, resWithout.Account) || !reflect.DeepEqual(resWith.History, resWithout.History) {
		t.Error("I-13: a factor-1 offer changed the result")
	}
}

// OF-10: on a stale read the future is still recomputed from the offers in
// hand, and nothing is recorded.
func TestStaleReadRecomputesTheFutureFromTheOffers(t *testing.T) {
	t.Parallel()
	loc := rome(t)
	now := at(t, time.October, 20, 10, 0)
	offerEnd := at(t, time.October, 23, 0, 0)
	periodStart := at(t, time.October, 1, 0, 0)

	in := scenario(t, now, 55)
	in.Response.Fresh = false
	in.Response.FetchedAt = at(t, time.October, 20, 9, 0)
	in.Response.Offers = offer2x(nil, &offerEnd)
	points := weekdayPoints(t, loc, now, 8)
	points = append(points, history.DailyPoint{Day: startOfDay(now, loc), Used: 55, DayStartUsed: 52, Work: ptr(6.0)})
	in.History["monthly"] = history.State{
		DailyUsage:    points,
		RecentSamples: []history.Reading{reading(at(t, time.October, 20, 7, 0), 52, 2), reading(at(t, time.October, 20, 9, 0), 55, 2)},
		FactorChanges: []quotaperiod.FactorChange{chg(periodStart, 2)},
	}
	res := snapshot.Build(in)
	w := res.Account.Windows[0]
	// The days after 10-23 count w = 2: U' = 1 + 2 + 12 = 15, as on a fresh read;
	// q uses it, while Units shows the real U = 9.
	exact(t, "q", w.Redistribution.PerUnit, 45.0/15)
	exact(t, "U shown", w.Redistribution.Units, 9)
	if !reflect.DeepEqual(res.History, in.History) {
		t.Error("OF-10: the stale read was recorded")
	}
}

// OF-12 / UU-6: an offer that started mid-window lowers the projection under
// 80 at three quarters of the period, and the under-use appears.
func TestOfferMakesUnderuseAppear(t *testing.T) {
	t.Parallel()
	loc := rome(t)
	now := at(t, time.October, 28, 10, 0)
	offerStart := at(t, time.October, 20, 0, 0)

	buildWith := func(offers []usage.Offer, changes []quotaperiod.FactorChange, withWork bool) snapshot.Input {
		in := scenario(t, now, 73)
		var points []history.DailyPoint
		used := 0.0
		for _, d := range []int{1, 2, 5, 6, 7, 8, 9, 12, 13, 14, 15, 16, 19} { // 13 days before 10-20, delta 4
			used += 4
			points = append(points, history.DailyPoint{Day: startOfDay(at(t, time.October, d, 0, 0), loc), Used: used, DayStartUsed: used - 4})
		}
		for _, d := range []int{20, 21, 22, 23, 26, 27} { // 6 days from 10-20, delta 2, work 4
			used += 2
			p := history.DailyPoint{Day: startOfDay(at(t, time.October, d, 0, 0), loc), Used: used, DayStartUsed: used - 2}
			if withWork {
				p.Work = ptr(4.0)
			}
			points = append(points, p)
		}
		today := history.DailyPoint{Day: startOfDay(now, loc), Used: 73, DayStartUsed: used} // x0 = 64
		if withWork {
			today.Work = ptr(18.0) // delta 9 at factor 2
		}
		points = append(points, today)
		in.History["monthly"] = history.State{
			DailyUsage:    points,
			RecentSamples: []history.Reading{reading(at(t, time.October, 28, 7, 0), 64, 2), reading(at(t, time.October, 28, 9, 0), 68, 2)},
			FactorChanges: changes,
		}
		in.Response.Offers = offers
		return in
	}

	t.Run("OF-12 UU-6 with the offer", func(t *testing.T) {
		t.Parallel()
		in := buildWith(offer2x(&offerStart, nil), []quotaperiod.FactorChange{chg(offerStart, 2)}, true)
		w := build(t, in)
		exact(t, "E/N", w.Units.Elapsed/w.Units.Total, 19.375/22) // the real units decide the quarters
		pWant := (47.0/19.375 + 2) / 2                            // X' = 73 - 26, p_r = 2
		exact(t, "proj", w.Summary.Projection, 73+pWant*2.625)    // 78.81
		if w.Underuse == nil {
			t.Fatal("UU-6: no under-use at proj 78.81")
		}
		exact(t, "unused", w.Underuse.Unused, 100-w.Summary.Projection)
		exact(t, "left", w.Underuse.Left, 27)
		if w.Overuse != nil {
			t.Errorf("over-use %+v", w.Overuse)
		}
	})
	t.Run("OF-12 without the offer", func(t *testing.T) {
		t.Parallel()
		w := build(t, buildWith(nil, nil, false))
		pWant := (73.0/19.375 + 2) / 2
		exact(t, "proj", w.Summary.Projection, 73+pWant*2.625) // 80.57
		if w.Underuse != nil {
			t.Errorf("under-use %+v without the offer at proj 80.57", w.Underuse)
		}
	})
}

// I-16: with constant work per working unit, a random schedule and a random
// offer, the projection from any moment of the period equals the real final
// percentage of the window. The scheduled case stays aligned to days: one read
// at 18:00 per day, only the reads up to now recorded, now at 10:00.
func TestOfferPropertyProjectionEqualsFinalPercentage(t *testing.T) {
	t.Parallel()
	loc := rome(t)
	periodStart := at(t, time.October, 1, 0, 0)
	for seed := int64(1); seed <= 16; seed++ {
		seed := seed
		t.Run(fmt.Sprintf("I-16 seed %d", seed), func(t *testing.T) {
			t.Parallel()
			rng := rand.New(rand.NewSource(seed))
			var days [7]float64
			for i := range days {
				switch rng.Intn(3) {
				case 0:
					days[i] = 0
				case 1:
					days[i] = 0.5
				default:
					days[i] = 1
				}
			}
			schedule := quotaperiod.Schedule{Enabled: true, Days: days, HoursPerDay: 8}
			// A random offer on day boundaries (sometimes none).
			var offers []usage.Offer
			if rng.Intn(4) > 0 {
				factor := []float64{2, 3}[rng.Intn(2)]
				startDay := 1 + rng.Intn(25)
				endDay := startDay + 1 + rng.Intn(33-startDay) // into November at most
				s := time.Date(2026, time.October, startDay, 0, 0, 0, 0, loc)
				e := time.Date(2026, time.October, endDay, 0, 0, 0, 0, loc)
				offers = []usage.Offer{{Label: "promo", Factor: factor, Windows: []string{"monthly"}, Source: usage.OfferProvider, StartsAt: &s, EndsAt: &e}}
			}
			factorAt := func(at time.Time) float64 { return usage.FactorAt(offers, nil, "monthly", at) }
			rate := 2.0 + rng.Float64()*3
			// The real final percentage of the window: constant work per unit.
			final := 0.0
			for d := 1; d <= 31; d++ {
				day := time.Date(2026, time.October, d, 18, 0, 0, 0, loc)
				final += rate * schedule.DayUnit(day, loc) / factorAt(day)
			}
			// Record only the reads up to now: one per day at 18:00 before today.
			nowDay := 5 + rng.Intn(24)
			now := time.Date(2026, time.October, nowDay, 10, 0, 0, 0, loc)
			state := history.State{}
			used := 0.0
			for d := 1; d < nowDay; d++ {
				day := time.Date(2026, time.October, d, 18, 0, 0, 0, loc)
				f := factorAt(day)
				used += rate * schedule.DayUnit(day, loc) / f
				state = history.Record(state, history.Sample{At: day, Used: used, Fresh: true, Factor: f, Future: usage.FutureChanges(offers, nil, "monthly", day)}, day,
					history.NewSettings(loc, 90, periodStart, state.DailyUsage, day))
			}
			in := snapshot.Input{
				History:  map[string]history.State{"monthly": state},
				Response: snapshot.Response{Windows: []snapshot.Window{billingS(t, used)}, Offers: offers, FetchedAt: now, Fresh: true},
				Settings: snapshot.Settings{Location: loc, Schedule: schedule, ChartDays: 7, TipDraw: 0.5},
				Now:      now,
			}
			w := build(t, in)
			if w.Summary == nil || !w.Summary.HasPace {
				t.Fatalf("no pace: %+v", w.Summary)
			}
			if math.Abs(w.Summary.Projection-final) > 1e-6 {
				t.Errorf("I-16: projection = %.9f, real final percentage = %.9f (offers %+v)", w.Summary.Projection, final, offers)
			}
		})
	}
}

// I-16 (schedule disabled): work is uniform in time, so with offers at any
// minute and now at any minute, the projection from any moment of the period
// equals the real final percentage exactly — on a billing cycle and on a
// rolling 7-day window, with two offers in the period. The reads stay one per
// day at 12:00 (plus one at now), so the recent pace over the last 3 days is
// exact too.
func TestOfferPropertyUniformWorkAnyMinute(t *testing.T) {
	t.Parallel()
	loc := rome(t)
	for seed := int64(1); seed <= 16; seed++ {
		seed := seed
		t.Run(fmt.Sprintf("I-16 uniform seed %d", seed), func(t *testing.T) {
			t.Parallel()
			rng := rand.New(rand.NewSource(1000 + seed))
			// September 2026 has no daylight saving change: every day is 24 h.
			billing := rng.Intn(2) == 0
			var period quotaperiod.Period
			id := "monthly"
			if billing {
				period = quotaperiod.Period{Kind: quotaperiod.BillingCycle,
					Start: time.Date(2026, time.September, 1, 0, 0, 0, 0, loc), End: time.Date(2026, time.October, 1, 0, 0, 0, 0, loc)}
			} else {
				id = "weekly"
				end := time.Date(2026, time.September, 8+rng.Intn(15), rng.Intn(24), rng.Intn(60), 0, 0, loc)
				period = quotaperiod.Period{Kind: quotaperiod.RollingDays, Start: end.Add(-7 * 24 * time.Hour), End: end}
			}
			// Two offers with bounds at any minute around the period.
			var offers []usage.Offer
			for i := 0; i < 2; i++ {
				if rng.Intn(4) == 0 {
					continue
				}
				factor := []float64{2, 3}[rng.Intn(2)]
				s := period.Start.Add(time.Duration(rng.Intn(40*24*60))*time.Minute - 12*time.Hour)
				e := s.Add(time.Duration(1+rng.Intn(30*24*60)) * time.Minute)
				offers = append(offers, usage.Offer{Label: "promo", Factor: factor, Windows: []string{id}, Source: usage.OfferProvider, StartsAt: &s, EndsAt: &e})
			}
			factorAt := func(at time.Time) float64 { return usage.FactorAt(offers, nil, id, at) }
			rate := 1.0 + rng.Float64()*3 // pp per hour of work
			// Now at any minute, at least 4 days into the period (so the last 3
			// completed days are full days).
			span := int(period.End.Sub(period.Start) / time.Minute)
			now := period.Start.Add(time.Duration((4*24*60 + rng.Intn(span-5*24*60)) * int(time.Minute)))
			// Each read adds rate x dt / f(read) of used; the model's work for
			// it is rate x dt exactly.
			state := history.State{}
			used := 0.0
			cursor := period.Start
			record := func(t time.Time) {
				f := factorAt(t)
				used += rate * t.Sub(cursor).Hours() / f
				state = history.Record(state, history.Sample{At: t, Used: used, Fresh: true, Factor: f, Future: usage.FutureChanges(offers, nil, id, t)}, t,
					history.NewSettings(loc, 90, period.Start, state.DailyUsage, t))
				cursor = t
			}
			// Reads every 24 h from the window start (plus one at now): each
			// covers exactly 24 h, so the recent pace over the last 3 days is
			// exact, and nothing before the first read is unaccounted.
			for t := period.Start; t.Before(now); t = t.Add(24 * time.Hour) {
				record(t)
			}
			if now.After(cursor) {
				record(now)
			}
			x := used
			// The real final percentage: the exact integral of rate / f over
			// (now, end], piecewise constant on the offer bounds.
			final := x
			for c := now; c.Before(period.End); {
				next := period.End
				for _, o := range offers {
					for _, bound := range []time.Time{*o.StartsAt, *o.EndsAt} {
						if bound.After(c) && bound.Before(next) {
							next = bound
						}
					}
				}
				final += rate * next.Sub(c).Hours() / factorAt(c)
				c = next
			}
			window := snapshot.Window{ID: id, Unit: pace.Percentage, Used: x, ResetsAt: period.End}
			if billing {
				window.Kind = quotaperiod.BillingCycle
				window.Length = 1
			} else {
				window.Kind = quotaperiod.RollingDays
				window.Length = 7
			}
			in := snapshot.Input{
				History:  map[string]history.State{id: state},
				Response: snapshot.Response{Windows: []snapshot.Window{window}, Offers: offers, FetchedAt: now, Fresh: true},
				Settings: snapshot.Settings{Location: loc, Schedule: quotaperiod.Schedule{Enabled: false, HoursPerDay: 8}, ChartDays: 7, TipDraw: 0.5},
				Now:      now,
			}
			w := build(t, in)
			if w.Summary == nil || !w.Summary.HasPace {
				t.Fatalf("no pace: %+v", w.Summary)
			}
			if math.Abs(w.Summary.Projection-final) > 1e-6 {
				t.Errorf("I-16 uniform: projection = %.9f, real final = %.9f (billing %v, offers %+v, now %v)", w.Summary.Projection, final, billing, offers, now)
			}
		})
	}
}
