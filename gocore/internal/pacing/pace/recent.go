package pace

import (
	"slices"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/pacing/history"
	"github.com/suppressio/aipermiler/gocore/internal/pacing/quotaperiod"
)

const (
	recentPaceDays    = 3
	recentPaceMinDays = 2
)

// RecentPace returns p_r in pp per working unit (D-3.7): over the last 3
// completed working days of the history, the sum of their work in today's
// percentage points — DailyPoint.Work, or the delta when no offer was in force
// that day, over f0 (#546, D-3.38) — over the sum of their units. Today and
// later days are excluded (still running), as are days off (unit 0) and reset
// days (their delta is not attributable). It is false with fewer than 2 usable
// days. A day's unit is its part inside the period (Period.DayUnitInside): on a
// rolling-days window the day it started weighs only the hours after the start,
// and earlier days are skipped (HYP#78).
//
// With f0 = 1 and no recorded work this is the plain delta-based pace, bit-identical
// (I-13). Points may come in any order.
func RecentPace(points []history.DailyPoint, schedule quotaperiod.Schedule, period quotaperiod.Period, now time.Time, loc *time.Location, f0 float64) (float64, bool) {
	today := quotaperiod.DayStart(now, loc)

	sorted := slices.SortedStableFunc(slices.Values(points), func(a, b history.DailyPoint) int { return a.Day.Compare(b.Day) })
	var work, units []float64
	for _, point := range sorted {
		delta, ok := point.Delta()
		unit := period.DayUnitInside(point.Day, loc, schedule, nil) // real units: p_r is work per unit of work time
		if !point.Day.Before(today) || !ok || unit <= 0 {
			continue
		}
		dayWork := delta
		if point.Work != nil {
			dayWork = *point.Work
		}
		work = append(work, dayWork/f0)
		units = append(units, unit)
	}
	work, units = lastN(work, recentPaceDays), lastN(units, recentPaceDays)
	if len(work) < recentPaceMinDays {
		return 0, false
	}
	var sumWork, sumUnit float64
	for i := range work {
		sumWork += work[i]
		sumUnit += units[i]
	}
	return sumWork / sumUnit, true
}

func lastN(values []float64, n int) []float64 {
	return values[max(0, len(values)-n):]
}
