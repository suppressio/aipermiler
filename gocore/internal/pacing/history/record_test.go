package history_test

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"testing"
	"time"
	_ "time/tzdata"

	"github.com/suppressio/aipermiler/gocore/internal/pacing/history"
)

func TestRecordFixtures(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile("testdata/record.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		ID            string
		Description   string
		Location      string
		RetentionDays int
		State         history.State
		Steps         []struct {
			Now    time.Time
			Sample history.Sample
			Period history.PeriodInput
			Want   history.State
		}
	}
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		t.Run(tc.ID+" "+tc.Description, func(t *testing.T) {
			t.Parallel()

			location, err := time.LoadLocation(tc.Location)
			if err != nil {
				t.Fatal(err)
			}
			state := tc.State
			for i, step := range tc.Steps {
				before := clone(state)
				got := history.Record(state, step.Sample, step.Now, history.Settings{
					Location: location, RetentionDays: tc.RetentionDays, Period: step.Period,
				})
				if !reflect.DeepEqual(state, before) {
					t.Fatalf("step %d mutated input: got %+v; want %+v", i, state, before)
				}
				assertState(t, got, step.Want)
				state = got
			}
		})
	}
}

func TestRecordIgnoredSample(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, time.October, 20, 10, 0, 0, 0, time.UTC)
	state := history.State{
		DailyUsage:    []history.DailyPoint{{Day: at.Add(-24 * time.Hour), Used: 60, DayStartUsed: 57}},
		RecentSamples: []history.Reading{{At: at, Used: 60}},
	}
	cases := []struct {
		name   string
		sample history.Sample
	}{
		{"stale value", history.Sample{At: at.Add(time.Hour), Used: 64, Fresh: false}},
		{"duplicate", history.Sample{At: at, Used: 60, Fresh: true}},
		{"duplicate timestamp with different value", history.Sample{At: at, Used: 64, Fresh: true}},
		{"older observation", history.Sample{At: at.Add(-time.Hour), Used: 59, Fresh: true}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			before := clone(state)
			// Even overdue retention must not change state on an ignored sample.
			got := history.Record(state, tc.sample, at.AddDate(0, 0, 10), history.Settings{
				Location: time.UTC, RetentionDays: 1,
			})
			if !reflect.DeepEqual(got, before) || !reflect.DeepEqual(state, before) {
				t.Fatalf("ignored sample changed state: got %+v; want %+v", got, before)
			}
		})
	}
}

func TestRecordDoesNotAliasInput(t *testing.T) {
	t.Parallel()

	at := time.Date(2026, time.October, 20, 10, 0, 0, 0, time.UTC)
	for _, sameDay := range []bool{true, false} {
		t.Run(map[bool]string{true: "update existing day", false: "append new day"}[sameDay], func(t *testing.T) {
			t.Parallel()

			day := time.Date(2026, time.October, 20, 0, 0, 0, 0, time.UTC)
			if !sameDay {
				day = day.AddDate(0, 0, -1)
			}
			daily := []history.DailyPoint{{Day: day, Used: 60, DayStartUsed: 57}, {Used: 999}, {Used: 998}}
			samples := []history.Reading{{At: at.Add(-time.Hour), Used: 60}, {Used: 999}, {Used: 998}}
			dailyBefore, samplesBefore := slices.Clone(daily), slices.Clone(samples)
			state := history.State{DailyUsage: daily[:1], RecentSamples: samples[:1]}
			got := history.Record(state, history.Sample{At: at, Used: 64, Fresh: true}, at, history.Settings{
				Location: time.UTC, RetentionDays: 30,
			})
			if !reflect.DeepEqual(daily, dailyBefore) || !reflect.DeepEqual(samples, samplesBefore) {
				t.Fatal("Record mutated input backing arrays (including spare capacity)")
			}
			if sameDay && (len(got.DailyUsage) != 1 || got.DailyUsage[0].Used != 64) {
				t.Fatalf("existing daily point was not updated: %+v", got.DailyUsage)
			}
			got.DailyUsage[0].Used = 1000
			got.RecentSamples[0].Used = 1000
			if !reflect.DeepEqual(daily, dailyBefore) || !reflect.DeepEqual(samples, samplesBefore) {
				t.Fatal("returned state aliases input backing arrays")
			}
		})
	}
}

func clone(state history.State) history.State {
	return history.State{DailyUsage: slices.Clone(state.DailyUsage), RecentSamples: slices.Clone(state.RecentSamples)}
}

func assertState(t *testing.T, got, want history.State) {
	t.Helper()
	if len(got.DailyUsage) != len(want.DailyUsage) || len(got.RecentSamples) != len(want.RecentSamples) {
		t.Fatalf("state lengths: got %+v; want %+v", got, want)
	}
	for i, point := range got.DailyUsage {
		other := want.DailyUsage[i]
		if !point.Day.Equal(other.Day) || point.Used != other.Used || point.DayStartUsed != other.DayStartUsed || point.Reset != other.Reset {
			t.Fatalf("daily point %d: got %+v; want %+v", i, point, other)
		}
	}
	for i, sample := range got.RecentSamples {
		other := want.RecentSamples[i]
		if !sample.At.Equal(other.At) || sample.Used != other.Used {
			t.Fatalf("sample %d: got %+v; want %+v", i, sample, other)
		}
	}
}

// D-3.35 (#509): what marks a day as a reset day, between two reads of that day.
func TestRecordMarksAResetDay(t *testing.T) {
	t.Parallel()

	day := time.Date(2026, time.October, 14, 0, 0, 0, 0, time.UTC)
	hour := func(h int) time.Time { return day.Add(time.Duration(h) * time.Hour) }
	cases := []struct {
		name           string
		previous, used float64
		start          time.Time
		want           bool
	}{
		{"new period, lower count", 9, 1, hour(22), true},
		{"new period, count already higher", 6, 8, hour(22), true},
		{"drop in the same period", 97, 6, day.AddDate(0, 0, -3), true},
		{"drop with an unknown period", 97, 6, time.Time{}, true},
		{"drop of 1 pp is noise", 40, 39, day.AddDate(0, 0, -3), false},
		{"rise in the same period", 6, 8, day.AddDate(0, 0, -3), false},
		{"period started before the previous read", 6, 8, hour(21), false},
		// A provider may report an unused window as starting now at every read.
		{"new period with nothing used before", 0, 0, hour(22), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			settings := history.Settings{Location: time.UTC, RetentionDays: 30, Period: history.PeriodInput{Start: tc.start}}
			state := history.State{
				DailyUsage:    []history.DailyPoint{{Day: day, Used: tc.previous, DayStartUsed: 5}},
				RecentSamples: []history.Reading{{At: hour(21), Used: tc.previous}},
			}
			state = history.Record(state, history.Sample{At: hour(23), Used: tc.used, Fresh: true}, hour(23), settings)
			if got := state.DailyUsage[0].Reset; got != tc.want {
				t.Fatalf("reset = %v, want %v", got, tc.want)
			}
			last := hour(23).Add(30 * time.Minute)
			state = history.Record(state, history.Sample{At: last, Used: tc.used + 1, Fresh: true}, last, settings)
			if got := state.DailyUsage[0].Reset; got != tc.want {
				t.Fatalf("reset after the next read = %v, want %v", got, tc.want)
			}
		})
	}
}

// Where daylight saving time starts at midnight the day has no 00:00 (#363): it
// still gets its own point, not one dated the day before.
func TestRecordOnADayWithoutMidnight(t *testing.T) {
	t.Parallel()
	loc, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Skip("timezone data not available:", err)
	}
	var state history.State
	for day := 5; day <= 7; day++ {
		at := time.Date(2026, 9, day, 12, 0, 0, 0, loc)
		settings := history.NewSettings(loc, 30, time.Date(2026, 9, 1, 0, 0, 0, 0, loc), state.DailyUsage, at)
		state = history.Record(state, history.Sample{At: at, Used: float64(day), Fresh: true}, at, settings)
	}
	var days []string
	for _, point := range state.DailyUsage {
		days = append(days, point.Day.In(loc).Format(time.DateOnly))
	}
	if want := []string{"2026-09-05", "2026-09-06", "2026-09-07"}; !slices.Equal(days, want) {
		t.Errorf("days = %v; want %v", days, want)
	}
}
