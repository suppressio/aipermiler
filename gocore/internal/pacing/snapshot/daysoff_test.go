package snapshot_test

import (
	"testing"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/pacing/history"
	"github.com/suppressio/aipermiler/gocore/internal/pacing/pace"
	"github.com/suppressio/aipermiler/gocore/internal/pacing/quotaperiod"
	"github.com/suppressio/aipermiler/gocore/internal/pacing/snapshot"
)

// glmWeekend is the GLM weekly window of #438 seen on Monday 2026-12-07 at
// 02:45: rolling 7 days started on Sunday 12-06 at 02:07, Monday-Friday × 8 h,
// 10.7 % used on the Sunday and 19.8 % now.
func glmWeekend(t *testing.T) snapshot.Input {
	t.Helper()
	loc := rome(t)
	now := at(t, time.December, 7, 2, 45)
	in := scenario(t, now, 19.8)
	in.Response.Windows[0] = snapshot.Window{
		ID: "weekly", Kind: quotaperiod.RollingDays, Length: 7, Unit: pace.Percentage, Used: 19.8,
		ResetsAt: at(t, time.December, 13, 2, 7),
	}
	in.History["weekly"] = history.State{
		DailyUsage: []history.DailyPoint{
			{Day: startOfDay(at(t, time.December, 6, 0, 0), loc), Used: 10.7, DayStartUsed: 0},
			{Day: startOfDay(now, loc), Used: 19.8, DayStartUsed: 10.7},
		},
		RecentSamples: []history.Reading{{At: at(t, time.December, 7, 1, 0), Used: 10.7}},
	}
	return in
}

// D-2.8, D-2.3 (#443, #444): a Sunday session at the start of the window adds
// its 2 h floor to the elapsed time, and today counts the 2 h floor too, so the
// pace is no longer hundreds of percent.
func TestUsageOnADayOffAddsElapsedTime(t *testing.T) {
	t.Parallel()
	w := build(t, glmWeekend(t))
	insideSunday := 1313.0 / 1440 // 02:07 to midnight
	total := 5 + 0.25*insideSunday
	elapsed := 0.25*insideSunday + 0.25
	exact(t, "N", w.Units.Total, total)
	exact(t, "E", w.Units.Elapsed, elapsed)
	exact(t, "e", w.Units.TodayElapsed, 0.25)
	exact(t, "R", w.Units.Remaining, total-elapsed)
	if !w.HasPacePercent {
		t.Fatal("no pace")
	}
	exact(t, "pace", w.PacePercent, 19.8*total/elapsed)
	if w.PacePercent > 250 {
		t.Errorf("pace %v, want near the 217 of the rule, not hundreds", w.PacePercent)
	}
}

// D-2.8: a day off without activity stays 0, and so does a day off before the
// start of the period.
func TestADayOffWithoutActivityStaysZero(t *testing.T) {
	t.Parallel()
	in := glmWeekend(t)
	state := in.History["weekly"]
	state.DailyUsage[0].Used = 0.03 // under the 0.05 pp noise
	state.DailyUsage[1].DayStartUsed = 0.03
	state.RecentSamples[0].Used = 0.03
	in.History["weekly"] = state
	in.Response.Windows[0].Used = 9.1
	in.Response.Windows[0].ResetsAt = at(t, time.December, 13, 2, 7)
	w := build(t, in)
	exact(t, "N", w.Units.Total, 5)
	exact(t, "E", w.Units.Elapsed, 0.25)
}
