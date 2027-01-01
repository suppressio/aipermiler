package outlook_test

import (
	"testing"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/pacing/outlook"
)

func TestNoticeFixtures(t *testing.T) {
	t.Parallel()

	var fixtures struct {
		Overuse []struct {
			ID, Description  string
			Used, Projection float64
			Usable, OK       bool
			Step             int
		}
		Underuse []struct {
			ID, Description                  string
			Used, Projection, Elapsed, Total float64
			OK                               bool
			Unused, Left                     float64
		}
		AlmostOut []struct {
			ID, Description string
			Used            float64
			Want            bool
		}
	}
	readFixture(t, "notice.json", &fixtures)

	for _, tc := range fixtures.Overuse {
		t.Run(tc.ID+" "+tc.Description, func(t *testing.T) {
			t.Parallel()

			got, ok := outlook.OveruseOf(tc.Used, tc.Projection, tc.Usable)
			if ok != tc.OK || (ok && (got.Step != tc.Step || got.Projection != tc.Projection)) {
				t.Fatalf("OveruseOf(%v, %v, %v) = %+v, %v; want step %d, %v", tc.Used, tc.Projection, tc.Usable, got, ok, tc.Step, tc.OK)
			}
		})
	}
	for _, tc := range fixtures.AlmostOut {
		t.Run(tc.ID+" "+tc.Description, func(t *testing.T) {
			t.Parallel()

			if got := outlook.AlmostOut(tc.Used); got != tc.Want {
				t.Fatalf("AlmostOut(%v) = %v, want %v", tc.Used, got, tc.Want)
			}
		})
	}
	for _, tc := range fixtures.Underuse {
		t.Run(tc.ID+" "+tc.Description, func(t *testing.T) {
			t.Parallel()

			got, ok := outlook.UnderuseOf(tc.Used, tc.Projection, tc.Elapsed, tc.Total)
			if ok != tc.OK || (ok && (!near(got.Unused, tc.Unused, 1e-9) || !near(got.Left, tc.Left, 1e-9))) {
				t.Fatalf("UnderuseOf = %+v, %v; want unused %v left %v, %v", got, ok, tc.Unused, tc.Left, tc.OK)
			}
		})
	}
}

// OU-8 and OU-9: the over-use of a rolling-hours window reads its projection
// at reset (D-3.20), and its run-out moment is now + autonomyHours (D-3.32).
func TestOveruseOfRollingHours(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	hourly, ok := outlook.HourlyOutlook(60, 20, true, now.Add(3*time.Hour), true, now, 3, 2)
	if !ok {
		t.Fatal("OU-8: no hourly outlook")
	}
	over, ok := outlook.OveruseOf(60, hourly.ProjectedAtReset, !hourly.ResetPassed)
	if !ok || over.Step != 0 || !near(over.Projection, 120, 1e-9) || !near(hourly.AutonomyHours, 2, 1e-9) {
		t.Fatalf("OU-8: %+v, %v, autonomy %v; want step 0 at 120, 2 h", over, ok, hourly.AutonomyHours)
	}

	passed, _ := outlook.HourlyOutlook(60, 20, true, now.Add(-time.Minute), true, now, 0, 2)
	if _, ok := outlook.OveruseOf(60, passed.ProjectedAtReset, !passed.ResetPassed); ok {
		t.Fatal("OU-9: an over-use with the reset passed")
	}
}
