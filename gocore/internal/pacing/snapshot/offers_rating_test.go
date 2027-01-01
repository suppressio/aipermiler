package snapshot_test

import (
	"testing"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/pacing/history"
	"github.com/suppressio/aipermiler/gocore/internal/pacing/quotaperiod"
	"github.com/suppressio/aipermiler/gocore/internal/pacing/snapshot"
)

// D-3.22 with offers: the rated days can precede the period. A 2x offer that
// ended with the previous week halves the share of those days, also when nothing
// changes inside the window on screen.
func TestRatingWeighsAnOfferOfThePreviousPeriod(t *testing.T) {
	t.Parallel()
	loc := rome(t)
	now, reset := at(t, time.October, 16, 12, 0), at(t, time.October, 21, 0, 0)
	in := scenario(t, now, 100.0/7)
	in.Settings.Schedule = quotaperiod.Schedule{Enabled: false, HoursPerDay: 8}
	in.Response.Windows[0] = snapshot.Window{ID: "weekly", Kind: quotaperiod.RollingDays, Length: 7, Unit: "percentage", Used: 2 * 100.0 / 7, ResetsAt: reset}
	share := 100.0 / 7
	var points []history.DailyPoint
	for d := 9; d <= 13; d++ { // steady work at factor 2: half the share
		from := float64(d-7) * share / 2
		points = append(points, history.DailyPoint{Day: startOfDay(at(t, time.October, d, 0, 0), loc), DayStartUsed: from, Used: from + share/2, Work: ptr(share)})
	}
	points = append(points,
		history.DailyPoint{Day: startOfDay(at(t, time.October, 14, 0, 0), loc), Used: share},
		history.DailyPoint{Day: startOfDay(at(t, time.October, 15, 0, 0), loc), DayStartUsed: share, Used: 2 * share})
	in.History["weekly"] = history.State{DailyUsage: points, FactorChanges: []quotaperiod.FactorChange{
		chg(at(t, time.October, 7, 0, 0), 2), chg(at(t, time.October, 14, 0, 0), 1),
	}}
	w := build(t, in)
	if w.Rating == nil || w.Rating.Stars != 5 || w.Rating.Average > 1e-9 {
		t.Errorf("rating = %+v, want 5 stars: the same work every day", w.Rating)
	}
}
