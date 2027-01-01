package pace_test

import (
	"testing"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/pacing/history"
	"github.com/suppressio/aipermiler/gocore/internal/pacing/pace"
)

func TestInstantPace(t *testing.T) {
	t.Parallel()

	var cases []struct {
		ID, Description, Now string
		Samples              [][2]any
		Want                 float64
		OK                   bool
	}
	readFixture(t, "instant.json", &cases)
	for _, tc := range cases {
		t.Run(tc.ID+" "+tc.Description, func(t *testing.T) {
			t.Parallel()

			now, err := time.Parse(time.RFC3339, tc.Now)
			if err != nil {
				t.Fatal(err)
			}
			samples := make([]history.Reading, 0, len(tc.Samples))
			for _, s := range tc.Samples {
				at, err := time.Parse(time.RFC3339, s[0].(string)) //nolint:forcetypeassert // fixture shape
				if err != nil {
					t.Fatal(err)
				}
				samples = append(samples, history.Reading{At: at, Used: s[1].(float64)}) //nolint:forcetypeassert // fixture shape
			}
			before := append([]history.Reading(nil), samples...)
			got, ok := pace.InstantPace(samples, now)
			if ok != tc.OK || !near(got, tc.Want) {
				t.Fatalf("InstantPace = %v, %v; want %v, %v", got, ok, tc.Want, tc.OK)
			}
			for i := range samples {
				if samples[i] != before[i] {
					t.Fatal("InstantPace modified its input")
				}
			}
		})
	}
}

// D-3.28: the instant trend, from the TR rows of docs/PACING.md.
func TestInstantTrend(t *testing.T) {
	t.Parallel()

	var cases []struct {
		ID, Description, Now, Want string
		Samples                    [][2]any
		OK                         bool
	}
	readFixture(t, "trend.json", &cases)
	for _, tc := range cases {
		t.Run(tc.ID+" "+tc.Description, func(t *testing.T) {
			t.Parallel()

			now, err := time.Parse(time.RFC3339, tc.Now)
			if err != nil {
				t.Fatal(err)
			}
			samples := make([]history.Reading, 0, len(tc.Samples))
			for _, s := range tc.Samples {
				at, err := time.Parse(time.RFC3339, s[0].(string)) //nolint:forcetypeassert // fixture shape
				if err != nil {
					t.Fatal(err)
				}
				samples = append(samples, history.Reading{At: at, Used: s[1].(float64)}) //nolint:forcetypeassert // fixture shape
			}
			before := append([]history.Reading(nil), samples...)
			got, ok := pace.InstantTrend(samples, now)
			if ok != tc.OK || (ok && got != pace.Trend(tc.Want)) {
				t.Fatalf("InstantTrend = %q, %v; want %q, %v", got, ok, tc.Want, tc.OK)
			}
			for i := range samples {
				if samples[i] != before[i] {
					t.Fatal("InstantTrend modified its input")
				}
			}
		})
	}
}

func TestCeilingTargetGauge(t *testing.T) {
	t.Parallel()

	var fixture struct {
		Ceiling []struct {
			ID, Description              string
			Remaining, Working, Calendar float64
			Want                         float64
			OK                           bool
		}
		Target []struct {
			ID, Description          string
			Ceiling, Ideal, Want     float64
			HasCeiling, HasIdeal, OK bool
		}
		Gauge []struct {
			ID, Description string
			V, Target, Want float64
		}
	}
	readFixture(t, "target.json", &fixture)
	for _, tc := range fixture.Ceiling {
		t.Run(tc.ID+" "+tc.Description, func(t *testing.T) {
			t.Parallel()

			got, ok := pace.Ceiling(tc.Remaining, tc.Working, tc.Calendar)
			if ok != tc.OK || !near(got, tc.Want) {
				t.Fatalf("Ceiling = %v, %v; want %v, %v", got, ok, tc.Want, tc.OK)
			}
		})
	}
	for _, tc := range fixture.Target {
		t.Run(tc.ID+" "+tc.Description, func(t *testing.T) {
			t.Parallel()

			got, ok := pace.Target(tc.Ceiling, tc.HasCeiling, tc.Ideal, tc.HasIdeal)
			if ok != tc.OK || !near(got, tc.Want) {
				t.Fatalf("Target = %v, %v; want %v, %v", got, ok, tc.Want, tc.OK)
			}
		})
	}
	for _, tc := range fixture.Gauge {
		t.Run(tc.ID+" "+tc.Description, func(t *testing.T) {
			t.Parallel()

			if got := pace.GaugePosition(tc.V, tc.Target); !near(got, tc.Want) {
				t.Fatalf("GaugePosition(%v, %v) = %v; want %v", tc.V, tc.Target, got, tc.Want)
			}
		})
	}
}

// D-3.39 with offers: each increment between two samples counts times the
// factor of the newer sample, over f0 — the pace is in today's pp per hour.
// With f0 = 1 and no recorded factor it is the endpoint difference, bit-identical (I-13).
func TestInstantPaceAtWithFactors(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, time.October, 20, 11, 0, 0, 0, time.UTC)
	f2 := 2.0
	samples := []history.Reading{
		{At: time.Date(2026, time.October, 20, 10, 0, 0, 0, time.UTC), Used: 40},
		{At: time.Date(2026, time.October, 20, 10, 30, 0, 0, time.UTC), Used: 41, Factor: &f2},
		{At: time.Date(2026, time.October, 20, 11, 0, 0, 0, time.UTC), Used: 43, Factor: &f2},
	}
	got, ok := pace.InstantPaceAt(samples, now, 2)
	if !ok || !near(got, 3) { // (1x2/2 + 2x2/2) / 1 h
		t.Errorf("InstantPaceAt f0=2 = %v, %v; want 3", got, ok)
	}
	got, ok = pace.InstantPaceAt(samples, now, 1)
	if !ok || !near(got, 6) { // (1x2/1 + 2x2/1) / 1 h
		t.Errorf("InstantPaceAt f0=1 = %v, %v; want 6", got, ok)
	}
	// The reset detection stays on the raw values: a drop restarts the span.
	dropped := []history.Reading{
		{At: time.Date(2026, time.October, 20, 10, 0, 0, 0, time.UTC), Used: 40},
		{At: time.Date(2026, time.October, 20, 10, 50, 0, 0, time.UTC), Used: 3, Factor: &f2},
		{At: time.Date(2026, time.October, 20, 11, 0, 0, 0, time.UTC), Used: 3.5, Factor: &f2},
	}
	got, ok = pace.InstantPaceAt(dropped, now, 2)
	if !ok || !near(got, 3) { // anchor after the reset: (3.5-3) x 2/2 over 10 min = 3 pp/h
		t.Errorf("after reset = %v, %v; want 3 pp/h", got, ok)
	}
	// No recorded factor, f0 = 1: bit-identical to InstantPace (I-13).
	plain := []history.Reading{
		{At: time.Date(2026, time.October, 20, 10, 0, 0, 0, time.UTC), Used: 40},
		{At: time.Date(2026, time.October, 20, 11, 0, 0, 0, time.UTC), Used: 43},
	}
	a, _ := pace.InstantPace(plain, now)
	b, _ := pace.InstantPaceAt(plain, now, 1)
	if a != b {
		t.Errorf("InstantPace = %.17g, InstantPaceAt f0=1 = %.17g, want identical", a, b)
	}
}
