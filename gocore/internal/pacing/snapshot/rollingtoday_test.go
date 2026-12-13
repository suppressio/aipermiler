package snapshot_test

import (
	"testing"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/pacing/advice"
	"github.com/suppressio/aipermiler/gocore/internal/pacing/history"
	"github.com/suppressio/aipermiler/gocore/internal/pacing/pace"
	"github.com/suppressio/aipermiler/gocore/internal/pacing/quotaperiod"
	"github.com/suppressio/aipermiler/gocore/internal/pacing/snapshot"
)

// rollingWeek is the window of B-10 and B-11 (#329): rolling 7 days from
// Wed 10-14 23:00, schedule disabled, seen at now with baseline x0 and x used.
func rollingWeek(t *testing.T, now time.Time, x0, x float64) snapshot.Input {
	t.Helper()
	in := scenario(t, now, x)
	in.Settings.Schedule = quotaperiod.Schedule{}
	in.Response.Windows[0] = snapshot.Window{
		ID: "weekly", Kind: quotaperiod.RollingDays, Length: 7, Unit: pace.Percentage, Used: x,
		ResetsAt: at(t, time.October, 21, 23, 0),
	}
	in.History["weekly"] = history.State{DailyUsage: []history.DailyPoint{
		{Day: startOfDay(now, rome(t)), Used: x, DayStartUsed: x0},
	}}
	return in
}

// todaySlot is the chart's slot for the local day of now.
func todaySlot(t *testing.T, w snapshot.WindowSnapshot, now time.Time) advice.Slot {
	t.Helper()
	day := startOfDay(now, rome(t))
	for _, slot := range w.Chart {
		if slot.Day.Equal(day) {
			return slot
		}
	}
	t.Fatalf("no chart slot for %v", day)
	return advice.Slot{}
}

// B-10: on the last, partial day of a rolling-days window today's unit is its
// part inside the window, like U, so B is what is left, not more (D-3.15).
func TestTodayBudgetOnTheLastPartialDay(t *testing.T) {
	t.Parallel()
	now := at(t, time.October, 21, 10, 0)
	w := build(t, rollingWeek(t, now, 80, 100.5))
	if !w.HasTodayBudget {
		t.Fatal("no today's budget")
	}
	exact(t, "B", w.TodayBudget, 20)
	slot := todaySlot(t, w, now)
	exact(t, "chart budget", slot.Budget, 20)
	if !slot.OverBudget {
		t.Error("today's slot not over with 20.5 used against 20")
	}
}

// B-11: on the first day, with one hour inside the window, B is the share of
// that hour, the same budget the chart gives the day once it is past.
func TestTodayBudgetOnTheFirstPartialDay(t *testing.T) {
	t.Parallel()
	now := at(t, time.October, 14, 23, 30)
	w := build(t, rollingWeek(t, now, 0, 2))
	if !w.HasTodayBudget {
		t.Fatal("no today's budget")
	}
	exact(t, "B", w.TodayBudget, 100.0/7/24)
	if !w.PaceAlert {
		t.Error("no pace alert with 2 used against 0.60")
	}
}
