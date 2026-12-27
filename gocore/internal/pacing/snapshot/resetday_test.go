package snapshot_test

import (
	"testing"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/pacing/history"
	"github.com/suppressio/aipermiler/gocore/internal/pacing/pace"
	"github.com/suppressio/aipermiler/gocore/internal/pacing/quotaperiod"
	"github.com/suppressio/aipermiler/gocore/internal/pacing/snapshot"
)

// read is one fresh reading of the weekly window and the reset it reported.
type read struct {
	at, resetsAt time.Time
	used         float64
}

// readWeek feeds the reads one after the other, as the service does, starting
// from an earlier day that ended at x0, and returns the last snapshot.
func readWeek(t *testing.T, schedule quotaperiod.Schedule, x0 float64, reads ...read) snapshot.WindowSnapshot {
	t.Helper()
	loc := rome(t)
	dayBefore := startOfDay(reads[0].at, loc).AddDate(0, 0, -1)
	stored := map[string]history.State{"weekly": {
		DailyUsage: []history.DailyPoint{{Day: dayBefore, Used: x0, DayStartUsed: x0}},
	}}
	var w snapshot.WindowSnapshot
	for _, r := range reads {
		in := scenario(t, r.at, r.used)
		in.Settings.Schedule = schedule
		in.Response.Windows[0] = snapshot.Window{
			ID: "weekly", Kind: quotaperiod.RollingDays, Length: 7, Unit: pace.Percentage, Used: r.used, ResetsAt: r.resetsAt,
		}
		in.History = stored
		result := snapshot.Build(in)
		stored, w = result.History, result.Account.Windows[0]
	}
	return w
}

// B-12, B-13, B-14, D-3.35 (#509): after a reset during the day the morning's
// baseline belongs to the old window, so the budget starts from a full quota
// and today's use is the new count, also once it passes the old baseline.
func TestTodayAfterANewPeriodStarted(t *testing.T) {
	t.Parallel()
	evening := at(t, time.October, 14, 22, 0)
	night := at(t, time.October, 14, 1, 0)
	cases := []struct {
		name       string
		start      time.Time
		x0, before float64
		readAt     time.Time
		now        time.Time
		x, budget  float64
	}{
		{"B-12", evening, 6, 9, at(t, time.October, 14, 21, 0), at(t, time.October, 14, 23, 0), 1, 100.0 / 7 * 2 / 24},
		{"B-13 just under the old baseline", evening, 6, 9, at(t, time.October, 14, 21, 0), at(t, time.October, 14, 23, 0), 5, 100.0 / 7 * 2 / 24},
		{"B-13 over the old baseline", evening, 6, 6, at(t, time.October, 14, 21, 0), at(t, time.October, 14, 23, 0), 8, 100.0 / 7 * 2 / 24},
		{"B-14", night, 97, 97, at(t, time.October, 14, 0, 5), at(t, time.October, 14, 10, 0), 1, 100.0 / 7 * 23 / 24},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			w := readWeek(t, quotaperiod.Schedule{}, tc.x0,
				read{at: tc.readAt, resetsAt: tc.start, used: tc.before},
				read{at: tc.now, resetsAt: tc.start.AddDate(0, 0, 7), used: tc.x})
			exact(t, "x0", w.Baseline, 0)
			exact(t, "used today", w.UsedToday, tc.x)
			exact(t, "B", w.TodayBudget, tc.budget)
			slot := todaySlot(t, w, tc.now)
			exact(t, "chart budget", slot.Budget, tc.budget)
			if slot.HasDelta {
				t.Errorf("delta of a reset day = %v, want none", slot.Delta)
			}
		})
	}
}

// B-15, B-16: a provider that gives the quota back early keeps the period, so
// the drop alone marks the reset; a drop of up to 1 pp is still noise.
func TestTodayAfterADropInTheSamePeriod(t *testing.T) {
	t.Parallel()
	end := at(t, time.October, 21, 22, 0)
	w := readWeek(t, quotaperiod.Schedule{}, 97,
		read{at: at(t, time.October, 20, 10, 0), resetsAt: end, used: 97},
		read{at: at(t, time.October, 20, 12, 0), resetsAt: end, used: 1},
		read{at: at(t, time.October, 20, 13, 0), resetsAt: end, used: 6})
	exact(t, "B-15 B", w.TodayBudget, 100/(1+22.0/24))
	exact(t, "B-15 used today", w.UsedToday, 6)

	w = readWeek(t, quotaperiod.Schedule{}, 40,
		read{at: at(t, time.October, 20, 10, 0), resetsAt: end, used: 40},
		read{at: at(t, time.October, 20, 12, 0), resetsAt: end, used: 39.6})
	exact(t, "B-16 x0", w.Baseline, 40)
	exact(t, "B-16 B", w.TodayBudget, 60/(1+22.0/24))
	exact(t, "B-16 used today", w.UsedToday, 0)
}

// C-18: once past, a reset day keeps in the chart the budget it had, and no
// delta although the new count ended above the old baseline.
func TestResetDayOnceItIsPast(t *testing.T) {
	t.Parallel()
	end := at(t, time.October, 21, 22, 0)
	w := readWeek(t, quotaperiod.Schedule{}, 6,
		read{at: at(t, time.October, 14, 21, 0), resetsAt: at(t, time.October, 14, 22, 0), used: 6},
		read{at: at(t, time.October, 14, 23, 0), resetsAt: end, used: 8},
		read{at: at(t, time.October, 15, 10, 0), resetsAt: end, used: 10})
	slot := slotOn(t, w, startOfDay(at(t, time.October, 14, 0, 0), rome(t)))
	exact(t, "budget", slot.Budget, 100.0/7*2/24)
	if slot.HasDelta || slot.OverBudget {
		t.Errorf("slot = %+v, want no delta and not over", slot)
	}
	exact(t, "x0 of the day after", w.Baseline, 8)
}

// D-2.8: on a day off the use after the reset is activity, whatever the old
// window's baseline was. D-3.3: the reset itself is not.
func TestUseAfterAResetOnADayOffIsActivity(t *testing.T) {
	t.Parallel()
	end := at(t, time.October, 25, 1, 0) // window from Sun 10-18 01:00
	first := read{at: at(t, time.October, 18, 0, 5), resetsAt: at(t, time.October, 18, 1, 0), used: 60}
	monday := func(x float64) read { return read{at: at(t, time.October, 19, 0, 30), resetsAt: end, used: x} }

	used := readWeek(t, weekdays(), 60, first, read{at: at(t, time.October, 18, 12, 0), resetsAt: end, used: 5}, monday(5))
	exact(t, "N with use on Sunday", used.Units.Total, 5+0.25*23/24)
	unused := readWeek(t, weekdays(), 60, first, read{at: at(t, time.October, 18, 12, 0), resetsAt: end, used: 0}, monday(0))
	exact(t, "N without", unused.Units.Total, 5)
}
