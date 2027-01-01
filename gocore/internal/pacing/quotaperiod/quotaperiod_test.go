package quotaperiod_test

import (
	"encoding/json"
	"math"
	"os"
	"testing"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/pacing/quotaperiod"
)

func fixtures[T any](t *testing.T, path string) []T {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rows []T
	if err := json.Unmarshal(data, &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) == 0 {
		t.Fatal("empty fixture file")
	}
	return rows
}

func instant(t *testing.T, value string) time.Time {
	t.Helper()
	if value == "" {
		return time.Time{}
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}

func location(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation("Europe/Rome")
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func schedule(name string) quotaperiod.Schedule {
	s := quotaperiod.Schedule{Enabled: name != "disabled", Days: [7]float64{0, 1, 1, 1, 1, 1, 0}, HoursPerDay: 8}
	if name == "half-friday" {
		s.Days[time.Friday] = 0.5
	}
	return s
}

func closeTo(t *testing.T, name string, got, want float64) {
	t.Helper()
	if math.IsNaN(got) || math.IsInf(got, 0) || math.Abs(got-want) > 1e-12 {
		t.Errorf("%s = %.17g, want %.17g", name, got, want)
	}
}

type unitsCase struct {
	ID, Description, Operation, Schedule string
	Kind                                 quotaperiod.Kind
	Start, End, Now                      string
	WorkedHours                          *float64
	Worked                               map[string]float64
	ExpectedBetween                      float64
	Expected                             quotaperiod.WorkingUnits
}

func TestWorkingUnitsFixtures(t *testing.T) {
	t.Parallel()
	for _, tc := range fixtures[unitsCase](t, "testdata/units.json") {
		t.Run(tc.ID+" "+tc.Description, func(t *testing.T) {
			t.Parallel()
			loc := location(t)
			s := schedule(tc.Schedule)
			s.Worked = tc.Worked
			if tc.Operation == "between" {
				got := quotaperiod.WorkingUnitsBetween(instant(t, tc.Start), instant(t, tc.End), loc, s, nil)
				closeTo(t, "W", got, tc.ExpectedBetween)
				return
			}
			if tc.Start == "" {
				tc.Start = "2026-10-01T00:00:00+02:00"
			}
			if tc.End == "" {
				tc.End = "2026-11-01T00:00:00+01:00"
			}
			if tc.Now == "" {
				tc.Now = "2026-10-20T10:00:00+02:00"
			}
			if tc.Kind == "" {
				tc.Kind = quotaperiod.BillingCycle
			}
			p := quotaperiod.Period{Kind: tc.Kind, Start: instant(t, tc.Start), End: instant(t, tc.End)}
			now := instant(t, tc.Now)
			got, ok := p.Units(now, loc, s, tc.WorkedHours, nil)
			if !ok {
				t.Fatal("day units unexpectedly unavailable")
			}
			closeTo(t, "N", got.Total, tc.Expected.Total)
			closeTo(t, "E", got.Elapsed, tc.Expected.Elapsed)
			closeTo(t, "R", got.Remaining, tc.Expected.Remaining)
			closeTo(t, "U", got.FromToday, tc.Expected.FromToday)
			closeTo(t, "e", got.TodayElapsed, tc.Expected.TodayElapsed)
			closeTo(t, "H", got.RemainingHours, tc.Expected.RemainingHours)
			closeTo(t, "I-8 E + R = N", got.Elapsed+got.Remaining, got.Total)
			if got.Elapsed < 0 || got.Remaining < 0 || got.TodayElapsed < 0 || got.TodayElapsed > s.DayUnit(now, loc)+1e-12 || got.FromToday+1e-12 < got.Remaining {
				t.Errorf("I-8 invalid units: %+v", got)
			}
		})
	}
}

type periodCase struct {
	ID, Description                         string
	Kind                                    quotaperiod.Kind
	Length, ManualDay                       int
	Reset, ProviderRenewal, Now, Start, End string
	DayUnits                                bool
	HoursLeft, DaysLeft                     *float64
}

func TestPeriodFixtures(t *testing.T) {
	t.Parallel()
	for _, tc := range fixtures[periodCase](t, "testdata/periods.json") {
		t.Run(tc.ID+" "+tc.Description, func(t *testing.T) {
			t.Parallel()
			loc := location(t)
			if tc.Now == "" {
				tc.Now = "2026-10-20T10:00:00+02:00"
			}
			now := instant(t, tc.Now)
			p, err := quotaperiod.ResolvePeriod(
				quotaperiod.Window{Kind: tc.Kind, Length: tc.Length, ResetsAt: instant(t, tc.Reset)},
				instant(t, tc.ProviderRenewal), quotaperiod.RenewalRule{Type: "dayOfMonth", Day: tc.ManualDay}, now, loc)
			if err != nil {
				t.Fatal(err)
			}
			if p.Kind != tc.Kind || !p.Start.Equal(instant(t, tc.Start)) || !p.End.Equal(instant(t, tc.End)) {
				t.Fatalf("period = %+v; want %s [%s, %s)", p, tc.Kind, tc.Start, tc.End)
			}
			_, ok := p.Units(now, loc, schedule(""), nil, nil)
			if ok != tc.DayUnits {
				t.Errorf("day units available = %v, want %v", ok, tc.DayUnits)
			}
			hours, hasHours := p.HoursUntilReset(now)
			if hasHours != !p.End.IsZero() {
				t.Errorf("hours availability = %v", hasHours)
			}
			if tc.HoursLeft != nil {
				closeTo(t, "hours left", hours, *tc.HoursLeft)
			}
			days, hasDays := p.DaysUntilReset(now, loc)
			if hasDays != !p.End.IsZero() {
				t.Errorf("days availability = %v", hasDays)
			}
			if tc.DaysLeft != nil {
				closeTo(t, "days left", days, *tc.DaysLeft)
			}
		})
	}
}

func TestRenewalFixtures(t *testing.T) {
	t.Parallel()
	type renewalCase struct {
		ID, Description, Type, Now, Expected string
		Day                                  int
		Error                                bool
	}
	for _, tc := range fixtures[renewalCase](t, "testdata/renewal.json") {
		t.Run(tc.ID+" "+tc.Description, func(t *testing.T) {
			t.Parallel()
			if tc.Type == "" {
				tc.Type = "dayOfMonth"
			}
			got, err := quotaperiod.ResolveRenewalDate(quotaperiod.RenewalRule{Type: tc.Type, Day: tc.Day}, instant(t, tc.Now), location(t))
			if (err != nil) != tc.Error {
				t.Fatalf("error = %v, want error %v", err, tc.Error)
			}
			if !got.Equal(instant(t, tc.Expected)) {
				t.Errorf("renewal = %v, want %s", got, tc.Expected)
			}
		})
	}
}

type runOutCase struct {
	ID, Description string
	Kind            quotaperiod.Kind
	Start, End, Now string
	WorkedHours     *float64
	Units           float64
	OK              bool
	Want            string
}

func TestRunOutDayFixtures(t *testing.T) {
	t.Parallel()
	for _, tc := range fixtures[runOutCase](t, "testdata/runout.json") {
		t.Run(tc.ID+" "+tc.Description, func(t *testing.T) {
			t.Parallel()
			loc := location(t)
			if tc.Kind == "" {
				tc.Kind = quotaperiod.BillingCycle
			}
			if tc.Start == "" {
				tc.Start = "2026-10-01T00:00:00+02:00"
			}
			if tc.End == "" {
				tc.End = "2026-11-01T00:00:00+01:00"
			}
			p := quotaperiod.Period{Kind: tc.Kind, Start: instant(t, tc.Start), End: instant(t, tc.End)}
			got, ok := p.RunOutDay(instant(t, tc.Now), loc, schedule(""), tc.WorkedHours, tc.Units)
			if ok != tc.OK || (ok && got.In(loc).Format(time.DateOnly) != tc.Want) {
				t.Fatalf("RunOutDay = %v, %v; want %s, %v", got, ok, tc.Want, tc.OK)
			}
		})
	}
}

// America/Santiago starts daylight saving time at midnight: on 2026-09-06 the
// clock goes from 00:00 to 01:00, so that day has no midnight and lasts 23 hours
// (#363). Every quantity of D-2.2..D-2.5 must count it once, for its real length.
func TestDayWithoutMidnight(t *testing.T) {
	t.Parallel()
	loc, err := time.LoadLocation("America/Santiago")
	if err != nil {
		t.Skip("timezone data not available:", err)
	}
	at := func(month time.Month, day, hour, minute int) time.Time {
		return time.Date(2026, month, day, hour, minute, 0, 0, loc)
	}
	first := at(9, 6, 1, 0)
	if got := quotaperiod.DayStart(at(9, 6, 12, 0), loc); !got.Equal(first) {
		t.Errorf("DayStart = %v; want %v", got, first)
	}
	if got := quotaperiod.AddDays(at(9, 5, 12, 0), 1, loc); !got.Equal(first) {
		t.Errorf("AddDays to the day = %v; want %v", got, first)
	}
	if got := quotaperiod.AddDays(first, 1, loc); !got.Equal(at(9, 7, 0, 0)) {
		t.Errorf("AddDays from the day = %v; want the next midnight", got)
	}

	workdays := quotaperiod.Schedule{Enabled: true, Days: [7]float64{1, 1, 1, 1, 1, 1, 1}, HoursPerDay: 8}
	month := quotaperiod.Period{Kind: quotaperiod.BillingCycle, Start: at(9, 1, 0, 0), End: at(10, 1, 0, 0)}
	units, ok := month.Units(at(9, 6, 12, 0), loc, workdays, nil, nil)
	if !ok || units.Total != 30 || units.Elapsed != 5 || units.Remaining != 25 {
		t.Errorf("billing units = %+v, %v; want N 30, E 5, R 25 (D-2.2, D-2.5)", units, ok)
	}

	// Noon to noon over the day: half of the 5th, the whole 6th, half of the 7th.
	short := quotaperiod.Period{Kind: quotaperiod.RollingDays, Start: at(9, 5, 12, 0), End: at(9, 7, 12, 0)}
	if units, ok := short.Units(short.Start, loc, workdays, nil, nil); !ok || math.Abs(units.Total-2) > 1e-9 {
		t.Errorf("rolling N = %v, %v; want 2 (D-2.2)", units.Total, ok)
	}

	// I-8 at every half hour around the change, schedule disabled.
	week := quotaperiod.Period{Kind: quotaperiod.RollingDays, Start: at(9, 3, 12, 0), End: at(9, 10, 12, 0)}
	for _, p := range []quotaperiod.Period{month, week} {
		for now := at(9, 5, 0, 0); now.Before(at(9, 8, 0, 0)); now = now.Add(30 * time.Minute) {
			units, ok := p.Units(now, loc, quotaperiod.Schedule{}, nil, nil)
			if !ok || units.TodayElapsed < 0 || units.TodayElapsed > 1 || math.Abs(units.Elapsed+units.Remaining-units.Total) > 1e-9 {
				t.Errorf("%s at %v: %+v, %v breaks I-8", p.Kind, now, units, ok)
			}
		}
	}

	for _, kind := range []quotaperiod.Kind{quotaperiod.BillingCycle, quotaperiod.RollingDays} {
		p := quotaperiod.Period{Kind: kind, Start: at(9, 3, 0, 0), End: at(9, 10, 0, 0)}
		got, ok := p.RunOutDay(at(9, 5, 0, 0), loc, workdays, nil, 2)
		if !ok || !got.Equal(first) {
			t.Errorf("%s RunOutDay = %v, %v; want %v", kind, got, ok, first)
		}
	}
}
