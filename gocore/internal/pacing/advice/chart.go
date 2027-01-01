package advice

import (
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/pacing/history"
	"github.com/suppressio/aipermiler/gocore/internal/pacing/pace"
	"github.com/suppressio/aipermiler/gocore/internal/pacing/quotaperiod"
)

// Slot is one day of the chart (D-3.23).
type Slot struct {
	Day time.Time
	// Delta is the consumption of a past day or today; HasDelta is false for
	// days to come, days without a point and reset days.
	Delta    float64
	HasDelta bool
	// FullShare is the even share s in pp, only inside the period — with
	// offers s times the mean weight of the day's part inside the window, so
	// that FullShare × DayUnit is s × u'(day) (D-3.23, D-3.39, #546 review).
	FullShare    float64
	HasFullShare bool
	// DayUnit is the real working unit of the day (D-2.1), a fraction of a
	// working day the app draws as such; it is never weighted (D-3.23).
	DayUnit float64
	// Budget is the moving budget: that morning's budget on a past day, today's
	// budget today, the redistributed quota ahead; none outside the period.
	Budget    float64
	HasBudget bool
	Upcoming  bool
	// OverBudget is Delta above the budget, or above the share times the day
	// unit where there is no budget; the same flag colours the bar and breaks
	// the streak (I-9).
	OverBudget bool
}

// ChartInput is what the chart needs; the period bounds are those of the window
// (Start zero or TotalUnits <= 0: no pacing, hence no share and no budget).
type ChartInput struct {
	Points   []history.DailyPoint
	Schedule quotaperiod.Schedule
	// Kind is the window's: a rolling-days window weighs each day's overlap
	// with [Start, End) (D-3.23, #329); billing cycles count whole local days.
	Kind         quotaperiod.Kind
	Start, End   time.Time
	TotalUnits   float64
	Now          time.Time
	Location     *time.Location
	PastDays     int
	UpcomingDays int
	// Weight is the timeline's mean-weight function of the window's offers
	// (#546, D-3.37): the shares and the budgets use it, over the day's part
	// inside the window; DayUnit stays the real unit. Nil is the plain path
	// (I-13).
	Weight quotaperiod.WeightFunc
	// TodayBudget is B, already computed for today (outlook.TodayBudget).
	TodayBudget    float64
	HasTodayBudget bool
	// PerUnit is q, the redistributed quota per working unit (outlook.Redistribute).
	PerUnit    float64
	HasPerUnit bool
}

// Chart returns the slots of the last PastDays days ending today followed by
// UpcomingDays days to come (D-3.23). The moving budget of a past day uses the
// rule of today's budget: what was left at the start of that day over the
// working units from that day to the reset, times the day's unit. On a
// rolling-days window a day's unit is only its part inside the window (#329).
// With offers the shares and the budgets use the weighted units of the day
// (D-3.39) — FullShare × DayUnit = s × u'(day) — while DayUnit stays the real
// unit the app draws; the deltas stay percentage points as consumed.
func Chart(in ChartInput) []Slot {
	loc := in.Location
	pacing := in.TotalUnits > 0 && !in.Start.IsZero() && !in.End.IsZero()
	today := quotaperiod.DayStart(in.Now, loc)
	firstDay, lastDay := quotaperiod.DayStart(in.Start, loc), quotaperiod.DayStart(in.End, loc)
	period := quotaperiod.Period{Kind: in.Kind, Start: in.Start, End: in.End}
	rolling := in.Kind == quotaperiod.RollingDays

	deltas := make(map[string]Delta)
	for _, d := range Deltas(in.Points, in.Schedule, in.TotalUnits, loc, in.Weight) {
		deltas[d.Day.Format(time.DateOnly)] = d
	}
	baselines := make(map[string]float64, len(in.Points))
	for _, point := range in.Points {
		baselines[point.Day.Format(time.DateOnly)] = point.Baseline()
	}

	slots := make([]Slot, 0, in.PastDays+in.UpcomingDays)
	for offset := 1 - in.PastDays; offset <= in.UpcomingDays; offset++ {
		day := quotaperiod.AddDays(today, offset, loc)
		key := day.Format(time.DateOnly)
		slot := Slot{Day: day, DayUnit: in.Schedule.DayUnit(day, loc), Upcoming: offset > 0}
		inPeriod := pacing && !day.Before(firstDay) && day.Before(lastDay)
		if rolling {
			// The day the window resets is partly inside it (#329).
			inPeriod = pacing && !day.Before(firstDay) && day.Before(in.End)
		}
		if inPeriod {
			if rolling {
				// Only the part of the day inside the window counts (#329).
				slot.DayUnit = period.DayUnitInside(day, loc, in.Schedule, nil)
			}
			share, ok := pace.EvenShare(in.TotalUnits)
			if ok {
				slot.FullShare, slot.HasFullShare = share, true
				if in.Weight != nil {
					slot.FullShare = share * in.dayWeight(day)
				}
			}
			slot.Budget, slot.HasBudget = in.budget(period, day, offset, key, slot.DayUnit, baselines)
		}
		if offset <= 0 {
			if d, ok := deltas[key]; ok && d.HasDelta {
				slot.Delta, slot.HasDelta = d.Delta, true
			}
		}
		limit, hasLimit := slot.Budget, slot.HasBudget
		if !hasLimit && slot.HasFullShare {
			limit, hasLimit = slot.FullShare*slot.DayUnit, true
		}
		slot.OverBudget = slot.HasDelta && hasLimit && slot.Delta > limit
		slots = append(slots, slot)
	}
	return slots
}

// dayWeight is the mean weight over the day's calendar part inside the window
// (D-3.37); 1 without offers or outside it.
func (in ChartInput) dayWeight(day time.Time) float64 {
	if in.Weight == nil {
		return 1
	}
	loc := in.Location
	a, b := day, quotaperiod.AddDays(day, 1, loc)
	if in.Kind == quotaperiod.RollingDays {
		if in.Start.After(a) {
			a = in.Start
		}
		if in.End.Before(b) {
			b = in.End
		}
	}
	if !a.Before(b) {
		return 1
	}
	return in.Weight(a, b)
}

// weightedUnit is u'(day), the day's real unit times the mean weight over its
// part inside the window (D-3.37); the plain unit without offers.
func (in ChartInput) weightedUnit(day time.Time, dayUnit float64) float64 {
	if in.Weight == nil {
		return dayUnit
	}
	return dayUnit * in.dayWeight(day)
}

func (in ChartInput) budget(period quotaperiod.Period, day time.Time, offset int, key string, dayUnit float64, baselines map[string]float64) (float64, bool) {
	switch {
	case offset == 0:
		return in.TodayBudget, in.HasTodayBudget
	case offset > 0:
		return in.PerUnit * in.weightedUnit(day, dayUnit), in.HasPerUnit
	}
	baseline, ok := baselines[key]
	if !ok {
		return 0, false
	}
	units := period.UnitsFrom(day, in.Location, in.Schedule, in.Weight)
	if units <= 0 {
		return 0, false
	}
	return pace.Remaining(baseline) / units * in.weightedUnit(day, dayUnit), true
}

// Stats are the peak, the average and the streak of the completed days of a chart.
type Stats struct {
	// Days is how many completed days have a delta.
	Days int
	// Peak and Average are over those days, days off included (D-3.24).
	Peak, Average float64
	// HasPeakAverage is false with fewer than 2 days: one day says nothing more
	// than its own value (C-8).
	HasPeakAverage bool
	// Streak counts back from the most recent completed day the days that did
	// not go over their limit (D-3.25); HasStreak is false without a limit to
	// compare with or without any consumption.
	Streak    int
	HasStreak bool
}

// Summarize computes the statistics on the chart slots, the same days and the
// same limit as the bars. Today and days to come are not judged (I-7).
func Summarize(chart []Slot, now time.Time, loc *time.Location) Stats {
	today := quotaperiod.DayStart(now, loc)
	var completed []Slot
	for _, slot := range chart {
		if !slot.Upcoming && slot.HasDelta && slot.Day.Before(today) {
			completed = append(completed, slot)
		}
	}
	stats := Stats{Days: len(completed)}
	if len(completed) == 0 {
		return stats
	}
	var sum float64
	hasLimit, consumed := false, false
	for _, slot := range completed {
		stats.Peak = max(stats.Peak, slot.Delta)
		sum += slot.Delta
		hasLimit = hasLimit || slot.HasBudget || slot.HasFullShare
		consumed = consumed || slot.Delta > 0
	}
	stats.Average = sum / float64(len(completed))
	stats.HasPeakAverage = len(completed) >= 2
	if !hasLimit || !consumed {
		return stats
	}
	stats.HasStreak = true
	for i := len(completed) - 1; i >= 0; i-- {
		slot := completed[i]
		if slot.DayUnit == 0 && slot.Delta == 0 {
			continue
		}
		if slot.OverBudget || (!slot.HasBudget && !slot.HasFullShare) {
			break
		}
		stats.Streak++
	}
	return stats
}
