package history_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/pacing/history"
)

// Work recording (#545): DailyPoint.work is what the window would have consumed
// that day without offers — the sum over the reads of the increase since the
// previous read times the factor in force at the read. It restarts like Used
// on a reset day, noise drops never make it negative, and it is omitted when
// no offer was in force that day (then the state is byte-identical to before).
func TestRecordWork(t *testing.T) {
	t.Parallel()
	utc := time.UTC
	day := func(month time.Month, d, h, minute int) time.Time {
		return time.Date(2026, month, d, h, minute, 0, 0, utc)
	}
	periodStart := day(time.October, 18, 0, 0)
	settings := func(state history.State, start time.Time, now time.Time) history.Settings {
		return history.NewSettings(utc, 30, start, state.DailyUsage, now)
	}
	record := func(state history.State, at time.Time, used, factor float64) history.State {
		return history.Record(state, history.Sample{At: at, Used: used, Fresh: true, Factor: factor}, at, settings(state, periodStart, at))
	}
	workOf := func(state history.State, day time.Time) (float64, bool) {
		t.Helper()
		for _, p := range state.DailyUsage {
			if p.Day.Equal(day) {
				if p.Work == nil {
					return 0, false
				}
				return *p.Work, true
			}
		}
		t.Fatalf("no point for %v", day)
		return 0, false
	}
	factorOfLast := func(state history.State) (float64, bool) {
		t.Helper()
		s := state.RecentSamples
		if len(s) == 0 {
			t.Fatal("no samples")
		}
		last := s[len(s)-1]
		if last.Factor == nil {
			return 1, false
		}
		return *last.Factor, true
	}

	t.Run("no offer: no work, no factor, byte-identical state", func(t *testing.T) {
		t.Parallel()
		state := history.Record(history.State{}, history.Sample{At: day(time.October, 20, 10, 0), Used: 50, Fresh: true}, day(time.October, 20, 10, 0),
			settings(history.State{}, periodStart, day(time.October, 20, 10, 0)))
		state = record(state, day(time.October, 20, 11, 0), 55, 0) // factor 0 means none
		w, ok := workOf(state, day(time.October, 20, 0, 0))
		if ok || w != 0 {
			t.Errorf("work = %v, %v; want absent", w, ok)
		}
		if f, ok := factorOfLast(state); ok || f != 1 {
			t.Errorf("last factor = %v, %v; want 1 (omitted)", f, ok)
		}
		data, err := json.Marshal(state)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "work") || strings.Contains(string(data), "factor") {
			t.Errorf("state without offers carries the new keys: %s", data)
		}
	})

	t.Run("offer starting and ending during the day", func(t *testing.T) {
		t.Parallel()
		state := history.State{}
		state = record(state, day(time.October, 19, 23, 0), 50, 0)
		state = record(state, day(time.October, 20, 10, 0), 55, 0) // factor 1: no work yet
		if w, ok := workOf(state, day(time.October, 20, 0, 0)); ok {
			t.Fatalf("work = %v before any offer; want absent", w)
		}
		state = record(state, day(time.October, 20, 11, 0), 60, 2)       // offer starts 10:30
		if w, _ := workOf(state, day(time.October, 20, 0, 0)); w != 15 { // (55-50) + (60-55)*2
			t.Errorf("work after the offer starts = %v, want 15", w)
		}
		if f, ok := factorOfLast(state); !ok || f != 2 {
			t.Errorf("last factor = %v, %v; want 2 recorded", f, ok)
		}
		state = record(state, day(time.October, 20, 12, 0), 62, 2)
		if w, _ := workOf(state, day(time.October, 20, 0, 0)); w != 19 { // 15 + 2*2
			t.Errorf("work = %v, want 19", w)
		}
		state = record(state, day(time.October, 20, 13, 0), 63, 1)       // offer ends 12:30
		if w, _ := workOf(state, day(time.October, 20, 0, 0)); w != 20 { // 19 + 1*1
			t.Errorf("work after the offer ends = %v, want 20", w)
		}
		if f, ok := factorOfLast(state); ok || f != 1 {
			t.Errorf("last factor = %v, %v; want 1 (omitted)", f, ok)
		}
		data, err := json.Marshal(state)
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), `"work":20`) || !strings.Contains(string(data), `"factor":2`) {
			t.Errorf("state with an offer lacks work/factor: %s", data)
		}
	})

	t.Run("reset during the day restarts the work", func(t *testing.T) {
		t.Parallel()
		state := history.State{}
		state = record(state, day(time.October, 19, 23, 0), 50, 0)
		state = record(state, day(time.October, 20, 10, 0), 55, 0)
		state = record(state, day(time.October, 20, 11, 0), 3, 2) // window reset: 55 -> 3
		point := state.DailyUsage[len(state.DailyUsage)-1]
		if !point.Reset || point.Used != 3 {
			t.Fatalf("point = %+v, want reset with used 3", point)
		}
		if w, _ := workOf(state, day(time.October, 20, 0, 0)); w != 6 { // 3*2 since the reset
			t.Errorf("work on the reset read = %v, want 6", w)
		}
		state = record(state, day(time.October, 20, 12, 0), 5, 2)
		if w, _ := workOf(state, day(time.October, 20, 0, 0)); w != 10 { // 6 + 2*2
			t.Errorf("work after the reset = %v, want 10", w)
		}
	})

	t.Run("a noise drop counts signed, not zero", func(t *testing.T) {
		t.Parallel()
		state := history.State{}
		state = record(state, day(time.October, 19, 23, 0), 50, 0)
		state = record(state, day(time.October, 20, 10, 0), 55, 0)
		state = record(state, day(time.October, 20, 11, 0), 54.5, 2)    // 0.5 pp drop: noise, signed
		if w, _ := workOf(state, day(time.October, 20, 0, 0)); w != 4 { // 5 + (54.5-55)*2
			t.Errorf("work after a noise drop = %v, want 4", w)
		}
		state = record(state, day(time.October, 20, 12, 0), 56, 2)
		if w, _ := workOf(state, day(time.October, 20, 0, 0)); w != 7 { // 4 + (56-54.5)*2
			t.Errorf("work = %v, want 7", w)
		}
	})

	t.Run("gap over days: the increase since the previous read counts on the read's day", func(t *testing.T) {
		t.Parallel()
		state := history.State{}
		state = record(state, day(time.October, 20, 10, 0), 55, 0)
		state = record(state, day(time.October, 21, 9, 0), 60, 3)
		if w, ok := workOf(state, day(time.October, 21, 0, 0)); !ok || w != 15 { // (60-55)*3
			t.Errorf("work = %v, %v; want 15", w, ok)
		}
		if _, ok := workOf(state, day(time.October, 20, 0, 0)); ok {
			t.Error("the previous day got a work field without an offer")
		}
		state = record(state, day(time.October, 21, 10, 0), 61, 3)
		if w, _ := workOf(state, day(time.October, 21, 0, 0)); w != 18 { // 15 + 1*3
			t.Errorf("work = %v, want 18", w)
		}
	})

	t.Run("period starting during the night: the new day counts from 0", func(t *testing.T) {
		t.Parallel()
		state := history.State{}
		state = record(state, day(time.October, 20, 23, 0), 80, 0)
		start := day(time.October, 21, 8, 0) // the new period starts during Oct 21
		at := day(time.October, 21, 9, 0)
		state = history.Record(state, history.Sample{At: at, Used: 5, Fresh: true, Factor: 2}, at, settings(state, start, at))
		point := state.DailyUsage[len(state.DailyUsage)-1]
		if point.DayStartUsed != 0 {
			t.Errorf("dayStartUsed = %v, want 0 on the period's first day", point.DayStartUsed)
		}
		if w, ok := workOf(state, day(time.October, 21, 0, 0)); !ok || w != 10 { // 5*2
			t.Errorf("work = %v, %v; want 10", w, ok)
		}
	})
}

// After a reset the work restarts only on the read that sees the reset
// (resetSince for THIS read); later reads of the same day accumulate from the
// previous read again, even though point.Reset stays true (#545 review).
func TestRecordWorkAfterAReset(t *testing.T) {
	t.Parallel()
	utc := time.UTC
	day := func(month time.Month, d, h, minute int) time.Time {
		return time.Date(2026, month, d, h, minute, 0, 0, utc)
	}
	periodStart := day(time.October, 18, 0, 0)
	settings := func(state history.State, start time.Time, now time.Time) history.Settings {
		return history.NewSettings(utc, 30, start, state.DailyUsage, now)
	}
	record := func(state history.State, at time.Time, used, factor float64) history.State {
		return history.Record(state, history.Sample{At: at, Used: used, Fresh: true, Factor: factor}, at, settings(state, periodStart, at))
	}
	workOf := func(state history.State) float64 {
		t.Helper()
		point := state.DailyUsage[len(state.DailyUsage)-1]
		if point.Work == nil {
			t.Fatal("work absent")
		}
		return *point.Work
	}

	t.Run("reset, then 20 at factor 2, then 30 at factor 1 → 50", func(t *testing.T) {
		t.Parallel()
		state := history.State{}
		state = record(state, day(time.October, 19, 23, 0), 50, 0)
		state = record(state, day(time.October, 20, 10, 0), 55, 0)
		state = record(state, day(time.October, 20, 11, 0), 20, 2) // reset: 55 → 20
		if got := workOf(state); got != 40 {
			t.Errorf("work after the reset = %v, want 40 (20*2)", got)
		}
		state = record(state, day(time.October, 20, 12, 0), 30, 1)
		if got := workOf(state); got != 50 {
			t.Errorf("work after the reset day goes on = %v, want 50 (40 + 10*1)", got)
		}
	})

	t.Run("reset, then 20 at factor 1, then 30 at factor 2 → 40", func(t *testing.T) {
		t.Parallel()
		state := history.State{}
		state = record(state, day(time.October, 19, 23, 0), 50, 0)
		state = record(state, day(time.October, 20, 10, 0), 55, 0)
		state = record(state, day(time.October, 20, 11, 0), 20, 1) // reset, no offer yet: no work
		if p := state.DailyUsage[len(state.DailyUsage)-1]; p.Work != nil {
			t.Fatalf("work = %v before any offer, want absent", *p.Work)
		}
		state = record(state, day(time.October, 20, 12, 0), 30, 2)
		if got := workOf(state); got != 40 {
			t.Errorf("work = %v, want 40 (20*1 + 10*2)", got)
		}
	})

	t.Run("two resets in the same day (a 5-hour window)", func(t *testing.T) {
		t.Parallel()
		state := history.State{}
		state = record(state, day(time.October, 19, 23, 0), 50, 0)
		state = record(state, day(time.October, 20, 10, 0), 55, 0)
		state = record(state, day(time.October, 20, 11, 0), 20, 2) // first reset
		state = record(state, day(time.October, 20, 12, 0), 25, 2) // 40 + 5*2 = 50
		if got := workOf(state); got != 50 {
			t.Errorf("work before the second reset = %v, want 50", got)
		}
		state = record(state, day(time.October, 20, 13, 0), 5, 2) // second reset: restarts
		if got := workOf(state); got != 10 {
			t.Errorf("work after the second reset = %v, want 10 (5*2)", got)
		}
		state = record(state, day(time.October, 20, 14, 0), 8, 1)
		if got := workOf(state); got != 13 {
			t.Errorf("work at the end = %v, want 13 (10 + 3*1)", got)
		}
	})
}

// Noise must not inflate the work: the signed delta times the factor is applied
// and the day's total is floored at 0, so an oscillation around a level nets to
// zero — the work ends equal to what Used implies (#545 review).
func TestRecordWorkNoiseOscillation(t *testing.T) {
	t.Parallel()
	utc := time.UTC
	day := func(month time.Month, d, h, minute int) time.Time {
		return time.Date(2026, month, d, h, minute, 0, 0, utc)
	}
	periodStart := day(time.October, 18, 0, 0)
	settings := func(state history.State, now time.Time) history.Settings {
		return history.NewSettings(utc, 30, periodStart, state.DailyUsage, now)
	}
	record := func(state history.State, at time.Time, used, factor float64) history.State {
		return history.Record(state, history.Sample{At: at, Used: used, Fresh: true, Factor: factor}, at, settings(state, at))
	}
	workOf := func(state history.State) float64 {
		t.Helper()
		point := state.DailyUsage[len(state.DailyUsage)-1]
		if point.Work == nil {
			return 0
		}
		return *point.Work
	}

	t.Run("long oscillation ends equal to what Used implies", func(t *testing.T) {
		t.Parallel()
		state := history.State{}
		state = record(state, day(time.October, 19, 23, 0), 10, 0) // day before: 10
		// Today oscillates 10 → 9.5 → 10 → 9.5 → 10 → 9.5 → 10 at factor 2; Used does not move.
		for i, used := range []float64{10, 9.5, 10, 9.5, 10, 9.5, 10} {
			state = record(state, day(time.October, 20, 10+i, 0), used, 2)
		}
		point := state.DailyUsage[len(state.DailyUsage)-1]
		want := (point.Used - point.DayStartUsed) * 2 // what Used implies: (10-10)*2
		if got := workOf(state); got != want {
			t.Errorf("work after the oscillation = %v, want %v (what Used implies)", got, want)
		}
	})

	t.Run("oscillation with a final rise", func(t *testing.T) {
		t.Parallel()
		state := history.State{}
		state = record(state, day(time.October, 19, 23, 0), 10, 0)
		for i, used := range []float64{10, 9.5, 10.5, 10, 10.5} {
			state = record(state, day(time.October, 20, 10+i, 0), used, 2)
		}
		point := state.DailyUsage[len(state.DailyUsage)-1]
		want := (point.Used - point.DayStartUsed) * 2 // (10.5-10)*2 = 1
		if got := workOf(state); got != want {
			t.Errorf("work = %v, want %v", got, want)
		}
	})
}
