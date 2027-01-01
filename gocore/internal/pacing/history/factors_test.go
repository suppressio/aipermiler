package history_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/pacing/history"
	"github.com/suppressio/aipermiler/gocore/internal/pacing/quotaperiod"
)

// The recorded factor timeline (#546, D-3.40): history.Record writes
// factorChanges on every fresh read — entries at or before the read kept, one
// added at the read if the factor differs from the timeline's value there, then
// the future changes known from the offers. OF-8: a window without daily points
// dates its first entry at the period's start. OF-9: an offer whose end was
// known ends at its exact moment even if the app was closed then.
func TestRecordFactorChanges(t *testing.T) {
	t.Parallel()
	utc := time.UTC
	day := func(month time.Month, d, h, minute int) time.Time {
		return time.Date(2026, month, d, h, minute, 0, 0, utc)
	}
	periodStart := day(time.October, 1, 0, 0)
	offerEnd := day(time.October, 23, 0, 0)
	settings := func(state history.State, now time.Time) history.Settings {
		return history.NewSettings(utc, 30, periodStart, state.DailyUsage, now)
	}
	change := func(at time.Time, factor float64) quotaperiod.FactorChange {
		return quotaperiod.FactorChange{At: at, Factor: factor}
	}
	record := func(state history.State, at time.Time, used, factor float64, future ...quotaperiod.FactorChange) history.State {
		return history.Record(state, history.Sample{At: at, Used: used, Fresh: true, Factor: factor, Future: future}, at, settings(state, at))
	}
	changesOf := func(state history.State) []quotaperiod.FactorChange { return state.FactorChanges }

	t.Run("OF-8 no daily point yet: the first entry is dated at the period start", func(t *testing.T) {
		t.Parallel()
		state := history.Record(history.State{}, history.Sample{At: day(time.October, 20, 10, 0), Used: 50, Fresh: true, Factor: 2,
			Future: []quotaperiod.FactorChange{change(offerEnd, 1)}}, day(time.October, 20, 10, 0), settings(history.State{}, day(time.October, 20, 10, 0)))
		got := changesOf(state)
		want := []quotaperiod.FactorChange{change(periodStart, 2), change(offerEnd, 1)}
		if len(got) != 2 || !got[0].At.Equal(want[0].At) || got[0].Factor != 2 || !got[1].At.Equal(want[1].At) || got[1].Factor != 1 {
			t.Errorf("factorChanges = %+v, want %+v", got, want)
		}
		// A later read at factor 1 after the end adds nothing: the timeline
		// already has 1 there.
		state = record(state, day(time.October, 23, 15, 0), 60, 1)
		got = changesOf(state)
		if len(got) != 2 || !got[0].At.Equal(periodStart) || !got[1].At.Equal(offerEnd) || got[1].Factor != 1 {
			t.Errorf("after the end read: factorChanges = %+v, want unchanged %+v", got, want)
		}
	})
	t.Run("OF-9 app closed when the offer ended: the end stays at its exact moment", func(t *testing.T) {
		t.Parallel()
		// A read before 14:00 recorded the offer's end as a future change at 14:00.
		state := history.State{}
		state = record(state, day(time.October, 23, 9, 0), 70, 2, change(day(time.October, 23, 14, 0), 1))
		// The app was closed at 14:00; the next read is at 18:00 with factor 1.
		state = record(state, day(time.October, 23, 18, 0), 72, 1)
		got := changesOf(state)
		if len(got) != 2 || !got[1].At.Equal(day(time.October, 23, 14, 0)) || got[1].Factor != 1 {
			t.Errorf("factorChanges = %+v, want the end at exactly 14:00", got)
		}
	})
	t.Run("a change at the read when daily points exist", func(t *testing.T) {
		t.Parallel()
		state := history.State{}
		state = record(state, day(time.October, 19, 18, 0), 50, 1) // first read: daily point created, factor 1
		state = record(state, day(time.October, 20, 10, 0), 55, 2) // offer starts: entry at the read
		got := changesOf(state)
		if len(got) != 1 || !got[0].At.Equal(day(time.October, 20, 10, 0)) || got[0].Factor != 2 {
			t.Errorf("factorChanges = %+v, want one entry at the 10:00 read with factor 2", got)
		}
	})
	t.Run("pruned by the daily retention, keeping the last entry before the cutoff", func(t *testing.T) {
		t.Parallel()
		state := history.State{}
		state = record(state, day(time.September, 5, 10, 0), 10, 2, change(day(time.September, 10, 0, 0), 3))
		state = record(state, day(time.September, 20, 10, 0), 20, 3)
		state = record(state, day(time.October, 20, 10, 0), 30, 1)
		got := changesOf(state)
		// Retention 30 days from 10-20: the cutoff is 09-21; the 09-05 start entry is
		// dropped but the last entry before the cutoff (09-10 00:00, factor 3) is
		// kept, and the 10-20 read at factor 1 adds its own entry.
		if len(got) != 2 || !got[0].At.Equal(day(time.September, 10, 0, 0)) || got[0].Factor != 3 ||
			!got[1].At.Equal(day(time.October, 20, 10, 0)) || got[1].Factor != 1 {
			t.Errorf("factorChanges = %+v, want the last entry before the cutoff plus the read's", got)
		}
	})
	t.Run("OF-14 D-3.40 all offers older than the retention: back to no field", func(t *testing.T) {
		t.Parallel()
		state := history.State{}
		state = record(state, day(time.September, 5, 10, 0), 10, 2, change(day(time.September, 10, 0, 0), 1))
		state = record(state, day(time.September, 20, 10, 0), 20, 1)
		state = record(state, day(time.October, 20, 10, 0), 30, 1)
		got := changesOf(state)
		// The only kept entry is the last one before the cutoff and its factor is 1:
		// it says what "before the first entry" already says, so it is dropped.
		if got != nil {
			t.Errorf("factorChanges = %+v, want nil", got)
		}
	})
	t.Run("OF-14 D-3.40 an unannounced end replaces nothing: all four changes kept", func(t *testing.T) {
		t.Parallel()
		state := history.State{}
		state = record(state, day(time.October, 5, 18, 0), 40, 1) // daily point exists: entries at the reads
		state = record(state, day(time.October, 6, 10, 0), 42, 2)
		state = record(state, day(time.October, 15, 10, 0), 50, 1) // the offer ended unannounced
		state = record(state, day(time.October, 18, 10, 0), 55, 3) // a second offer
		state = record(state, day(time.October, 22, 10, 0), 60, 1)
		got := changesOf(state)
		want := []quotaperiod.FactorChange{
			change(day(time.October, 6, 10, 0), 2),
			change(day(time.October, 15, 10, 0), 1),
			change(day(time.October, 18, 10, 0), 3),
			change(day(time.October, 22, 10, 0), 1),
		}
		if len(got) != len(want) {
			t.Fatalf("factorChanges = %+v, want %+v", got, want)
		}
		for i := range want {
			if !got[i].At.Equal(want[i].At) || got[i].Factor != want[i].Factor {
				t.Fatalf("factorChanges = %+v, want %+v", got, want)
			}
		}
	})
	t.Run("D-3.40 no offer: no entries, byte-identical state", func(t *testing.T) {
		t.Parallel()
		state := history.Record(history.State{}, history.Sample{At: day(time.October, 20, 10, 0), Used: 50, Fresh: true}, day(time.October, 20, 10, 0),
			settings(history.State{}, day(time.October, 20, 10, 0)))
		if state.FactorChanges != nil {
			t.Errorf("factorChanges = %+v, want nil", state.FactorChanges)
		}
		data, err := json.Marshal(state)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "factorChanges") {
			t.Errorf("state without offers carries factorChanges: %s", data)
		}
		// A stale read writes nothing either.
		state = history.Record(state, history.Sample{At: day(time.October, 20, 11, 0), Used: 51, Fresh: false, Factor: 2}, day(time.October, 20, 11, 0), settings(state, day(time.October, 20, 11, 0)))
		if state.FactorChanges != nil {
			t.Errorf("stale read wrote factorChanges: %+v", state.FactorChanges)
		}
	})
	t.Run("an unknown period start dates the first entry at the read", func(t *testing.T) {
		t.Parallel()
		at := day(time.October, 20, 10, 0)
		s := history.NewSettings(utc, 30, time.Time{}, nil, at)
		state := history.Record(history.State{}, history.Sample{At: at, Used: 50, Fresh: true, Factor: 3}, at, s)
		got := changesOf(state)
		if len(got) != 1 || !got[0].At.Equal(at) || got[0].Factor != 3 {
			t.Errorf("factorChanges = %+v, want one entry at the read with factor 3", got)
		}
	})
}
