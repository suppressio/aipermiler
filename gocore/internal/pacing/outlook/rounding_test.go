package outlook_test

import (
	"testing"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/pacing/outlook"
)

// The hourly projection rounds the product before the sum on every
// architecture (HYP#368): a fused multiply-add (arm64, amd64 v3) would give
// 4.8999999999999995 and documents generated there would differ from the
// fixtures written on amd64.
func TestHourlyProjectionRoundsTheSameOnEveryArchitecture(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, time.October, 20, 10, 0, 0, 0, time.UTC)
	resetsAt := now.Add(130 * time.Minute)
	got, ok := outlook.HourlyOutlook(1, 9.0/5, true, resetsAt, true, now, 130*time.Minute.Hours(), 99/(9.0/5))
	if !ok || got.ProjectedAtReset != 4.9 {
		t.Fatalf("HourlyOutlook = %+v, %v; want ProjectedAtReset exactly 4.9", got, ok)
	}
}
