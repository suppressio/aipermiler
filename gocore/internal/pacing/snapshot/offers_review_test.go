package snapshot_test

import (
	"encoding/json"
	"math"
	"reflect"
	"testing"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/pacing/history"
	"github.com/suppressio/aipermiler/gocore/internal/pacing/quotaperiod"
	"github.com/suppressio/aipermiler/gocore/internal/pacing/snapshot"
	"github.com/suppressio/aipermiler/gocore/internal/usage"
)

// The review of #546 on the end-to-end rows of docs/PACING.md §3.19: the
// timeline at now (D-3.36), X' after a reset inside the window (D-3.38,
// B-15), the fresh-install term (D-3.38), the autonomy past the reset
// (D-3.39, I-14) and what reaches the app (D-3.18, D-3.23). Scenario S unless
// stated.

// OF-15 (point 3, D-3.36): a manual offer added between two reads is not yet
// recorded — the timeline must hold f0 from now on, so the hours after now
// weigh 1, not 2. Billing: the projection; rolling hours: projectedAtReset.
func TestManualOfferNotYetRecordedHoldsF0FromNow(t *testing.T) {
	t.Parallel()
	loc := rome(t)
	now := at(t, time.October, 20, 10, 0)
	offerEnd := at(t, time.October, 23, 0, 0)
	manual := []usage.Offer{{Label: "manual 2x", Factor: 2, Windows: []string{"monthly"}, Source: usage.OfferManual, EndsAt: &offerEnd}}

	t.Run("D-3.36 billing R' through the projection", func(t *testing.T) {
		t.Parallel()
		buildWith := func(recorded []quotaperiod.FactorChange) snapshot.WindowSnapshot {
			in := scenario(t, now, 56)
			points := weekdayPoints(t, loc, now, 0) // no work: no offer was recorded
			points = append(points, history.DailyPoint{Day: startOfDay(now, loc), Used: 56, DayStartUsed: 52})
			in.History["monthly"] = history.State{
				DailyUsage:    points,
				RecentSamples: []history.Reading{reading(at(t, time.October, 20, 7, 0), 52, 1), reading(at(t, time.October, 20, 9, 0), 53, 1), reading(at(t, time.October, 20, 10, 0), 56, 1)},
				FactorChanges: recorded,
			}
			in.ManualOffers = manual
			in.Response.Fresh = false // a stale read records nothing
			return build(t, in)
		}
		w := buildWith(nil)
		// f0 = 2 from now on: the past days (nothing recorded, f = 1) weigh 2,
		// the rest of today and 10-21/22 weigh 1, from 10-23 weigh 2:
		// E' = 13x2 + 0.375x2 = 26.75, R' = 0.625 + 14 = 14.625, N' = 331/8.
		// X' = 28 (every raw delta halves), p_r = 2, p = 219/107.
		exact(t, "s", w.Redistribution.EvenShare, 800.0/331)
		exact(t, "q", w.Redistribution.PerUnit, 528.0/185) // U' = 17/12 + 14 = 185/12
		exact(t, "B", w.TodayBudget, 816.0/185)
		exact(t, "U shown", w.Redistribution.Units, 9)
		pWant := (28.0/13.375 + 2) / 2
		exact(t, "proj", w.Summary.Projection, 56+pWant*(117.0/8))
		// The same build with the change recorded at now is identical: the
		// timeline holds {now, f0} in both cases.
		recorded := buildWith([]quotaperiod.FactorChange{chg(now, 2)})
		if w.Summary.Projection != recorded.Summary.Projection || w.Redistribution.PerUnit != recorded.Redistribution.PerUnit {
			t.Errorf("unrecorded manual offer: proj %v q %v; recorded: proj %v q %v",
				w.Summary.Projection, w.Redistribution.PerUnit, recorded.Summary.Projection, recorded.Redistribution.PerUnit)
		}
	})
	t.Run("D-3.36 rolling-hours projection", func(t *testing.T) {
		t.Parallel()
		end := at(t, time.October, 20, 13, 0)
		offerEnd := at(t, time.October, 20, 11, 0)
		manual := []usage.Offer{{Label: "manual 2x", Factor: 2, Windows: []string{"five_hour"}, Source: usage.OfferManual, EndsAt: &offerEnd}}
		in := scenario(t, now, 42)
		in.Response.Windows[0] = snapshot.Window{ID: "five_hour", Kind: quotaperiod.RollingHours, Length: 5, Unit: "percentage", Used: 42, ResetsAt: end}
		in.History["five_hour"] = history.State{RecentSamples: []history.Reading{reading(at(t, time.October, 20, 9, 0), 40, 1), reading(at(t, time.October, 20, 10, 0), 42, 1)}}
		in.ManualOffers = manual
		in.Response.Fresh = false // a stale read records nothing
		w := build(t, in)
		if w.Hourly == nil {
			t.Fatal("no hourly outlook")
		}
		// The hours after now weigh 1 until 11:00 and 2 after: left = 1 + 4 = 5.
		// v = (42-40) x (1/f0) / 1 h = 1: the samples predate the manual offer.
		exact(t, "v", w.InstantPace, 1)
		exact(t, "projectedAtReset", w.Hourly.ProjectedAtReset, 42+1*5)
		exact(t, "x*", w.IdealUsed, 400.0/9) // gone = 2hx2 = 4 of 9 weighted hours
		exact(t, "autonomyHours", w.Hourly.AutonomyHours, 3+(58-5)/2.0)
	})
}

// OF-16 (point 4, D-3.38, B-15): the provider gives the quota back early, same
// period — a reset day inside the window. X' restarts at the reset point
// (baseline 0): the points before it belong to the old window.
func TestPeriodWorkRestartsAtResetInsideWindow(t *testing.T) {
	t.Parallel()
	loc := rome(t)
	now := at(t, time.October, 20, 10, 0)
	offerStart := at(t, time.October, 12, 0, 0)

	buildWith := func(shuffle bool) snapshot.Input {
		in := scenario(t, now, 23)
		// Old window: 10-01..10-09, delta 10 each (used up to 70). Reset on
		// 10-12 (quota back early, same period): used 5, work 10 at factor 2.
		// Then 10-13..10-19 delta 3 (work 6), today x0 = 20, x = 23, work 6.
		var points []history.DailyPoint
		used := 0.0
		for _, d := range []int{1, 2, 5, 6, 7, 8, 9} { // old window, delta 10 each
			used += 10
			points = append(points, history.DailyPoint{Day: startOfDay(at(t, time.October, d, 0, 0), loc), Used: used, DayStartUsed: used - 10})
		}
		// The reset on 10-12: the count starts over at 5 (baseline 0).
		points = append(points, history.DailyPoint{Day: startOfDay(at(t, time.October, 12, 0, 0), loc), Used: 5, DayStartUsed: 80, Reset: true, Work: ptr(10.0)})
		used = 5
		for _, d := range []int{13, 14, 15, 16, 19} { // delta 3 each, work 6 at factor 2
			points = append(points, history.DailyPoint{Day: startOfDay(at(t, time.October, d, 0, 0), loc), Used: used + 3, DayStartUsed: used, Work: ptr(6.0)})
			used += 3
		}
		points = append(points, history.DailyPoint{Day: startOfDay(now, loc), Used: 23, DayStartUsed: 20, Work: ptr(6.0)})
		if shuffle { // the history may store them in any order
			reversed := make([]history.DailyPoint, len(points))
			for i, point := range points {
				reversed[len(points)-1-i] = point
			}
			points = reversed
		}
		in.History["monthly"] = history.State{
			DailyUsage:    points,
			RecentSamples: []history.Reading{reading(at(t, time.October, 20, 7, 0), 20, 2), reading(at(t, time.October, 20, 9, 0), 21, 2)},
			FactorChanges: []quotaperiod.FactorChange{chg(offerStart, 2)},
		}
		in.Response.Offers = offer2x(&offerStart, nil)
		return in
	}

	t.Run("B-15 billing reset inside the window, points shuffled", func(t *testing.T) {
		t.Parallel()
		w := build(t, buildWith(true))
		// X' = 23: the sums restart at the 10-12 point (baseline 0); without the
		// restart the old window's points would drag it to 0.
		pWant := (23.0/13.375 + 3) / 2 // p_r = 3 (work 6 / f0 2 over unit 1)
		exact(t, "proj", w.Summary.Projection, 23+pWant*(69.0/8))
		// The same input with the points in order gives the same projection.
		ordered := build(t, buildWith(false))
		if w.Summary.Projection != ordered.Summary.Projection {
			t.Errorf("shuffled: proj %v, ordered: proj %v", w.Summary.Projection, ordered.Summary.Projection)
		}
	})
	t.Run("B-15 rolling-days window with a reset day, offer factor != f0", func(t *testing.T) {
		t.Parallel()
		windowStart := at(t, time.October, 14, 23, 0)
		windowEnd := at(t, time.October, 21, 23, 0)
		offerEnd := at(t, time.October, 17, 0, 0) // f0 = 1 at now, the offer's factor 2 differs
		now := at(t, time.October, 17, 18, 38)
		in := scenario(t, now, 30)
		in.Settings.Schedule = quotaperiod.Schedule{Enabled: false, Days: weekdays().Days, HoursPerDay: 8}
		in.Response.Windows[0] = snapshot.Window{ID: "weekly", Kind: quotaperiod.RollingDays, Length: 7, Unit: "percentage", Used: 30, ResetsAt: windowEnd}
		points := []history.DailyPoint{
			{Day: startOfDay(at(t, time.October, 17, 0, 0), loc), Used: 30, DayStartUsed: 4}, // today
			{Day: startOfDay(at(t, time.October, 14, 0, 0), loc), Used: 6, DayStartUsed: 0, Work: ptr(12.0)},
			{Day: startOfDay(at(t, time.October, 16, 0, 0), loc), Used: 4, DayStartUsed: 20, Reset: true, Work: ptr(8.0)}, // reset mid-window
			{Day: startOfDay(at(t, time.October, 15, 0, 0), loc), Used: 12, DayStartUsed: 6, Work: ptr(12.0)},
		}
		in.History["weekly"] = history.State{DailyUsage: points,
			FactorChanges: []quotaperiod.FactorChange{chg(windowStart, 2), chg(offerEnd, 1)}}
		in.Response.Offers = offerOn("weekly", &windowStart, &offerEnd)
		w := build(t, in)
		// X' = 34: the restart at 10-16 keeps only its term (8/1 - 4 = 4) and
		// today's (0); without it the 10-14/10-15 terms (6 each) would remain.
		pWant := (34*1440.0/4058 + 576.0/25) / 2 // E = 4058/1440, p_r = 24 / (25/24)
		exact(t, "proj", w.Summary.Projection, 30+pWant*(6022.0/1440))
	})
}

// OF-16 (point 5, D-3.38): the fresh-install term is P x (f(period start)/f0 - 1),
// not P x (w(start) - 1). A past offer (recorded, ended before the first
// daily point) doubled the unaccounted part of x.
func TestFreshInstallTermUsesThePeriodStartFactor(t *testing.T) {
	t.Parallel()
	loc := rome(t)
	now := at(t, time.October, 20, 10, 0)
	periodStart := at(t, time.October, 1, 0, 0)
	offerEnd := at(t, time.October, 15, 0, 0)

	in := scenario(t, now, 56)
	// Fresh install: only today's point exists; the recorded timeline still
	// remembers the offer [10-01, 10-15). f0 = 1 now.
	in.History["monthly"] = history.State{
		DailyUsage:    []history.DailyPoint{{Day: startOfDay(now, loc), Used: 56, DayStartUsed: 52}},
		RecentSamples: []history.Reading{reading(at(t, time.October, 20, 7, 0), 52, 1), reading(at(t, time.October, 20, 9, 0), 53, 1)},
		FactorChanges: []quotaperiod.FactorChange{chg(periodStart, 2), chg(offerEnd, 1)},
	}
	w := build(t, in)
	// P = 52, f(start) = 2, f0 = 1: X' = 56 + 52 x (2/1 - 1) = 108.
	pWant := 108.0 / 13.375                                   // no completed day: p = X'/E
	exact(t, "proj", w.Summary.Projection, 56+pWant*(69.0/8)) // 125.64
	if w.Overuse == nil || w.Overuse.Step != 1 {
		t.Errorf("over-use = %+v, want step 1 at proj %.2f", w.Overuse, w.Summary.Projection)
	}
}

// OF-17 (point 6, I-14, D-3.39): an offer that ends exactly at the reset covers the
// whole window — every field equals the no-offer build, on all three kinds of
// window. And a schedule with every day off gives a finite autonomy that
// survives the JSON encoding.
func TestOfferEndingExactlyAtTheResetEqualsNoOffer(t *testing.T) {
	t.Parallel()
	loc := rome(t)
	now := at(t, time.October, 20, 10, 0)

	t.Run("I-14 billing cycle", func(t *testing.T) {
		t.Parallel()
		periodStart := at(t, time.October, 1, 0, 0)
		end := at(t, time.November, 1, 0, 0)
		start := at(t, time.September, 30, 0, 0)
		withOffer := ofOne(t, 56, offer2x(&start, &end), []quotaperiod.FactorChange{chg(periodStart, 2)})
		without := ofOne(t, 56, nil, nil)
		state := without.History["monthly"]
		for i := range state.DailyUsage {
			state.DailyUsage[i].Work = nil
		}
		for i := range state.RecentSamples {
			state.RecentSamples[i].Factor = nil
		}
		without.History["monthly"] = state
		got, want := build(t, withOffer), build(t, without)
		got.Offer = nil // the offer mark (#548) is metadata, not a pacing quantity (I-14)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("I-14 billing: the offer ending at the reset changed the snapshot:\n got %+v\nwant %+v", got, want)
		}
	})
	t.Run("I-14 rolling days", func(t *testing.T) {
		t.Parallel()
		windowStart := at(t, time.October, 14, 23, 0)
		windowEnd := at(t, time.October, 21, 23, 0)
		start := at(t, time.October, 14, 22, 0)

		base := func(offers []usage.Offer, changes []quotaperiod.FactorChange, withWork bool) snapshot.Input {
			now := at(t, time.October, 17, 18, 38)
			in := scenario(t, now, 30)
			in.Settings.Schedule = quotaperiod.Schedule{Enabled: false, Days: weekdays().Days, HoursPerDay: 8}
			in.Response.Windows[0] = snapshot.Window{ID: "weekly", Kind: quotaperiod.RollingDays, Length: 7, Unit: "percentage", Used: 30, ResetsAt: windowEnd}
			points := []history.DailyPoint{
				{Day: startOfDay(at(t, time.October, 14, 0, 0), loc), Used: 0, DayStartUsed: 0},
				{Day: startOfDay(at(t, time.October, 15, 0, 0), loc), Used: 6, DayStartUsed: 0},
				{Day: startOfDay(at(t, time.October, 16, 0, 0), loc), Used: 10, DayStartUsed: 6},
				{Day: startOfDay(at(t, time.October, 17, 0, 0), loc), Used: 30, DayStartUsed: 10},
			}
			if withWork { // work = factor x delta on every day of the offer
				points[1].Work = ptr(12.0)
				points[2].Work = ptr(8.0)
				points[3].Work = ptr(40.0) // today: 2 x delta 20, as record() keeps it
			}
			in.History["weekly"] = history.State{DailyUsage: points, FactorChanges: changes}
			in.Response.Offers = offers
			return in
		}
		got := build(t, base(offerOn("weekly", &start, &windowEnd), []quotaperiod.FactorChange{chg(windowStart, 2)}, true))
		without := base(nil, nil, false)
		state := without.History["weekly"]
		for i := range state.DailyUsage {
			state.DailyUsage[i].Work = nil
		}
		without.History["weekly"] = state
		want := build(t, without)
		got.Offer = nil // the offer mark (#548) is metadata, not a pacing quantity (I-14)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("I-14 rolling days: the offer ending at the reset changed the snapshot:\n got %+v\nwant %+v", got, want)
		}
	})
	t.Run("I-14 rolling hours", func(t *testing.T) {
		t.Parallel()
		start := at(t, time.October, 20, 8, 0)
		end := at(t, time.October, 20, 13, 0)
		offerStart := at(t, time.October, 20, 7, 0)

		base := func(offers []usage.Offer, changes []quotaperiod.FactorChange, withFactor bool) snapshot.Input {
			in := scenario(t, now, 42)
			in.Response.Windows[0] = snapshot.Window{ID: "five_hour", Kind: quotaperiod.RollingHours, Length: 5, Unit: "percentage", Used: 42, ResetsAt: end}
			f := 1.0
			if withFactor {
				f = 2
			}
			in.History["five_hour"] = history.State{
				RecentSamples: []history.Reading{reading(at(t, time.October, 20, 9, 0), 40, f)},
				FactorChanges: changes,
			}
			in.Response.Offers = offers
			return in
		}
		got := build(t, base(offerOn("five_hour", &offerStart, &end), []quotaperiod.FactorChange{chg(start, 2)}, true))
		want := build(t, base(nil, nil, false))
		got.Offer = nil // the offer mark (#548) is metadata, not a pacing quantity (I-14)
		if !reflect.DeepEqual(got, want) {
			t.Errorf("I-14 rolling hours: the offer ending at the reset changed the snapshot:\n got %+v\nwant %+v", got, want)
		}
	})
	t.Run("D-3.39 a schedule with every day off has a finite autonomy", func(t *testing.T) {
		t.Parallel()
		offerStart := at(t, time.October, 18, 0, 0)
		in := scenario(t, now, 56)
		in.Settings.Schedule = quotaperiod.Schedule{Enabled: true, Days: [7]float64{}, HoursPerDay: 8}
		points := []history.DailyPoint{
			{Day: startOfDay(at(t, time.October, 16, 0, 0), loc), Used: 4, DayStartUsed: 0},
			{Day: startOfDay(at(t, time.October, 19, 0, 0), loc), Used: 8, DayStartUsed: 0},
			{Day: startOfDay(now, loc), Used: 56, DayStartUsed: 52, Work: ptr(8.0)},
		}
		in.History["monthly"] = history.State{
			DailyUsage:    points,
			RecentSamples: []history.Reading{reading(at(t, time.October, 20, 7, 0), 52, 2), reading(at(t, time.October, 20, 9, 0), 53, 2)},
			FactorChanges: []quotaperiod.FactorChange{chg(offerStart, 2)},
		}
		in.Response.Offers = offer2x(&offerStart, nil)
		res := snapshot.Build(in)
		w := res.Account.Windows[0]
		if w.Summary == nil || !w.Summary.HasAutonomy {
			t.Fatalf("no autonomy: %+v", w.Summary)
		}
		if math.IsInf(w.Summary.Autonomy, 0) || math.IsNaN(w.Summary.Autonomy) {
			t.Fatalf("autonomy = %v, must be finite (it goes into the JSON)", w.Summary.Autonomy)
		}
		if _, err := json.Marshal(res); err != nil {
			t.Fatalf("the result does not marshal: %v", err)
		}
	})
}
