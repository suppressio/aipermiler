package advice

import (
	"slices"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/pacing/history"
	"github.com/suppressio/aipermiler/gocore/internal/pacing/quotaperiod"
)

// Delta is the consumption of one local day next to that day's ideal share.
type Delta struct {
	Day time.Time
	// Delta is Used - DayStartUsed in pp; HasDelta is false when the window was
	// reset in between (not attributable to that day's use, D-3.21).
	Delta    float64
	HasDelta bool
	// IdealShare is s * u(day) in pp (with offers s * u'(day), D-3.39);
	// HasShare is false without pacing (totalUnits <= 0). It is 0 on a day off.
	IdealShare float64
	HasShare   bool
}

// Deltas returns one entry per daily point, oldest first (D-3.21). totalUnits
// is N (with offers N', D-3.37), the working units of the whole period; 0 or
// less means no pacing. A nil weight is the plain path (I-13).
func Deltas(points []history.DailyPoint, schedule quotaperiod.Schedule, totalUnits float64, loc *time.Location, weight quotaperiod.WeightFunc) []Delta {
	sorted := slices.SortedStableFunc(slices.Values(points), func(a, b history.DailyPoint) int { return a.Day.Compare(b.Day) })
	result := make([]Delta, 0, len(sorted))
	for _, point := range sorted {
		entry := Delta{Day: point.Day}
		entry.Delta, entry.HasDelta = point.Delta()
		if totalUnits > 0 {
			day := quotaperiod.DayStart(point.Day, loc)
			entry.IdealShare, entry.HasShare = applyDayWeight(weight, day, loc, schedule.DayUnit(day, loc))*(100/totalUnits), true
		}
		result = append(result, entry)
	}
	return result
}

// applyDayWeight multiplies a day's unit by the mean weight over the whole day
// (D-3.37); a nil weight returns it unchanged (I-13).
func applyDayWeight(weight quotaperiod.WeightFunc, day time.Time, loc *time.Location, unit float64) float64 {
	if weight == nil {
		return unit
	}
	return unit * weight(day, quotaperiod.AddDays(day, 1, loc))
}
