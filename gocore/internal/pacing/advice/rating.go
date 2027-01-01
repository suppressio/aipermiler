package advice

import (
	"math"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/pacing/history"
	"github.com/suppressio/aipermiler/gocore/internal/pacing/quotaperiod"
)

// maxDeviation caps one day's deviation from its share: a day without use and
// a day at twice the share or more are equally far from the ideal (D-3.22).
const maxDeviation = 1

// Rating is the consistency over the last completed days.
type Rating struct {
	// Stars is 1 to 5.
	Stars int
	// Average is the mean of the capped daily deviations from the share, 0 on
	// the ideal every day, at full precision.
	Average float64
}

// Rate returns the consistency rating over the completed local days of the last
// `days` days before today (D-3.22): per day min(1, |delta - share| / share),
// symmetric so it no longer rewards saving (HYP#67); days off (share 0) and
// reset days (no delta) are skipped;
// today is never rated. With offers the share of the day is s * u'(day) (D-3.39):
// totalUnits is N' and weight the timeline's mean-weight function; a nil weight
// is the plain path (I-13). It is false when no day is usable, when nothing was
// consumed on the rated days (five stars for an unused quota said nothing) or
// without pacing (totalUnits <= 0). Rolling-hours windows have no rating: the
// caller does not ask.
func Rate(points []history.DailyPoint, schedule quotaperiod.Schedule, totalUnits float64, now time.Time, loc *time.Location, days int, weight quotaperiod.WeightFunc) (Rating, bool) {
	today := quotaperiod.DayStart(now, loc)
	first := quotaperiod.AddDays(today, -days, loc)
	var sum float64
	var count int
	consumed := false
	for _, day := range Deltas(points, schedule, totalUnits, loc, weight) {
		if day.Day.Before(first) || !day.Day.Before(today) || !day.HasShare || day.IdealShare <= 0 || !day.HasDelta {
			continue
		}
		if day.Delta > 0 {
			consumed = true
		}
		sum += min(maxDeviation, math.Abs(day.Delta-day.IdealShare)/day.IdealShare)
		count++
	}
	if count == 0 || !consumed {
		return Rating{}, false
	}
	average := sum / float64(count)
	return Rating{Stars: stars(average), Average: average}, true
}

func stars(average float64) int {
	switch {
	case average <= 0.10:
		return 5
	case average <= 0.25:
		return 4
	case average <= 0.50:
		return 3
	case average <= 0.75:
		return 2
	default:
		return 1
	}
}
