package quotaperiod

import "time"

// Schedule uses Sunday-first weights (0, 0.5 or 1) and positive HoursPerDay.
// Its inputs are normalized by the caller, outside this pure package.
type Schedule struct {
	Enabled     bool
	Days        [7]float64
	HoursPerDay float64
	// Worked holds, per local day off (DayKey), the hours of activity seen on
	// it: such a day weighs what was worked, not 0 (D-2.8). Set by the caller
	// from the history; nil when no day off has activity.
	Worked map[string]float64
}

// DayKey is the key of a local day in Schedule.Worked.
func DayKey(day time.Time, loc *time.Location) string {
	return day.In(loc).Format(time.DateOnly)
}

// DayUnit is the scheduled weight of a local calendar day (D-2.1); a day off
// with activity weighs the hours worked, at least 2 h, over hoursPerDay (D-2.8).
func (s Schedule) DayUnit(day time.Time, loc *time.Location) float64 {
	if !s.Enabled {
		return 1
	}
	unit := s.Days[day.In(loc).Weekday()]
	if unit > 0 || s.HoursPerDay <= 0 {
		return unit
	}
	if hours, ok := s.Worked[DayKey(day, loc)]; ok {
		return min(1, max(2, hours)/s.HoursPerDay)
	}
	return 0
}

// WorkingUnitsBetween sums whole local days in [start, end), truncating both
// bounds to local midnight. This is W for billing cycles (D-2.2); with an offer
// timeline it is W' (D-3.37), each day weighted by its mean weight over the
// day. A nil weight is the plain W, bit-identical (I-13).
func WorkingUnitsBetween(start, end time.Time, loc *time.Location, schedule Schedule, weight WeightFunc) float64 {
	return workingUnitsBetween(start, end, loc, schedule, weight)
}

func workingUnitsBetween(start, end time.Time, loc *time.Location, schedule Schedule, weight WeightFunc) float64 {
	end = DayStart(end, loc)
	var units float64
	for day := DayStart(start, loc); day.Before(end); day = AddDays(day, 1, loc) {
		units += applyWeight(weight, day, AddDays(day, 1, loc), schedule.DayUnit(day, loc))
	}
	return units
}

// applyWeight multiplies the units of the calendar part [a, b) by its mean
// weight; a nil weight returns them unchanged, so the plain walk keeps its
// exact bits (I-13).
func applyWeight(weight WeightFunc, a, b time.Time, units float64) float64 {
	if weight == nil {
		return units
	}
	return units * weight(a, b)
}

// DayUnitInside is the working unit a local day counts for in this period (D-3.7,
// D-3.23): on a rolling-days window with a known start, only its part inside the
// window, Wᵣ(max(start, day), min(end, day + 1)) (D-2.2), so the day the window
// started weighs the hours after the start, the day it resets the hours before
// the reset (#329), and a day outside it 0 (HYP#78). Otherwise the whole day's
// unit. With an offer timeline it is u'(day) (D-3.37), the unit times the mean
// weight over the day's part inside the window; a nil weight is the plain one,
// bit-identical (I-13).
func (p Period) DayUnitInside(day time.Time, loc *time.Location, schedule Schedule, weight WeightFunc) float64 {
	return p.dayUnitInside(day, loc, schedule, weight)
}

func (p Period) dayUnitInside(day time.Time, loc *time.Location, schedule Schedule, weight WeightFunc) float64 {
	start := DayStart(day, loc)
	if p.Kind != RollingDays || p.Start.IsZero() {
		return applyWeight(weight, start, AddDays(start, 1, loc), schedule.DayUnit(start, loc))
	}
	end := AddDays(start, 1, loc)
	if !p.End.IsZero() && p.End.Before(end) {
		end = p.End
	}
	if p.Start.After(start) {
		start = p.Start
	}
	if !start.Before(end) {
		return 0
	}
	return rollingUnitsBetween(start, end, loc, schedule, weight)
}

// UnitsFrom is the working units from the start of a local day to the reset:
// on a rolling-days window with a known start Wᵣ(max(start, day), end), the
// part of each day inside the window (D-2.2, #329); otherwise whole local days,
// W(day, end). Zero without a reset or past it. With an offer timeline it is
// W'(day, end) (D-3.37); a nil weight is the plain one, bit-identical (I-13).
func (p Period) UnitsFrom(day time.Time, loc *time.Location, schedule Schedule, weight WeightFunc) float64 {
	return p.unitsFrom(day, loc, schedule, weight)
}

func (p Period) unitsFrom(day time.Time, loc *time.Location, schedule Schedule, weight WeightFunc) float64 {
	if p.End.IsZero() {
		return 0
	}
	from := DayStart(day, loc)
	if p.Kind != RollingDays || p.Start.IsZero() {
		return workingUnitsBetween(from, p.End, loc, schedule, weight)
	}
	if p.Start.After(from) {
		from = p.Start
	}
	return rollingUnitsBetween(from, p.End, loc, schedule, weight)
}

// WorkingUnits contains N, E, R, U, e and H from PACING.md D-2.2..D-2.7.
// Values retain full precision, including the last partial local day.
type WorkingUnits struct {
	Total          float64
	Elapsed        float64
	Remaining      float64
	FromToday      float64
	TodayElapsed   float64
	RemainingHours float64
}

// Units returns day-based units, or false for rolling hours or missing bounds.
// workedHours is today's observed activity span, nil when no activity was seen;
// rolling days ignore it and use weighted real overlap instead (D-2.3..D-2.6).
// With an offer timeline weight is not nil and the result is the weighted
// N', E', R', U', e', H' (D-3.37); a nil weight is the plain units, bit-identical
// (I-13).
func (p Period) Units(now time.Time, loc *time.Location, schedule Schedule, workedHours *float64, weight WeightFunc) (WorkingUnits, bool) {
	if (p.Kind != BillingCycle && p.Kind != RollingDays) || p.Start.IsZero() || p.End.IsZero() {
		return WorkingUnits{}, false
	}
	between := func(start, end time.Time) float64 { return workingUnitsBetween(start, end, loc, schedule, weight) }
	if p.Kind == RollingDays {
		between = func(start, end time.Time) float64 { return rollingUnitsBetween(start, end, loc, schedule, weight) }
	}
	result := WorkingUnits{Total: between(p.Start, p.End)}
	today := DayStart(now, loc)
	current := now
	if p.Kind == BillingCycle {
		current = today
	}
	switch {
	case current.Before(p.Start):
		result.Remaining = result.Total
		result.FromToday = result.Total
	case !current.Before(p.End):
		result.Elapsed = result.Total
	default:
		switch {
		case weight == nil && p.Kind == RollingDays:
			// The plain path, unchanged: R = U − e and N the walk over the window.
			dayStart := today
			if p.Start.After(dayStart) {
				dayStart = p.Start
			}
			result.FromToday = between(dayStart, p.End)
			result.TodayElapsed = p.rollingTodayElapsed(now, loc, schedule, workedHours)
			result.Elapsed = between(p.Start, dayStart) + result.TodayElapsed
			result.Remaining = result.FromToday - result.TodayElapsed
		case weight == nil:
			result.TodayElapsed = todayElapsed(now, loc, schedule, workedHours)
			result.FromToday = between(today, p.End)
			result.Elapsed = between(p.Start, today) + result.TodayElapsed
			result.Remaining = result.FromToday - result.TodayElapsed
		case p.Kind == RollingDays:
			dayStart := today
			if p.Start.After(dayStart) {
				dayStart = p.Start
			}
			dayEnd := AddDays(today, 1, loc)
			if p.End.Before(dayEnd) {
				dayEnd = p.End
			}
			e := p.rollingTodayElapsed(now, loc, schedule, workedHours)
			uToday := rollingUnitsBetween(dayStart, dayEnd, loc, schedule, nil)
			after := between(AddDays(today, 1, loc), p.End)
			result.TodayElapsed = e * weight(dayStart, now)
			result.Elapsed = between(p.Start, dayStart) + result.TodayElapsed
			// The rest of today stands for [now, end of today's part inside the
			// window) at its mean weight (D-3.37); U' and u'(today) keep the
			// mean over the whole of today, and N' = E' + R' (I-15).
			result.Remaining = (uToday-e)*weight(now, dayEnd) + after
			result.FromToday = uToday*weight(dayStart, dayEnd) + after
			result.Total = result.Elapsed + result.Remaining
		default:
			dayEnd := AddDays(today, 1, loc)
			if p.End.Before(dayEnd) {
				dayEnd = p.End
			}
			e := todayElapsed(now, loc, schedule, workedHours)
			uToday := schedule.DayUnit(today, loc)
			after := between(dayEnd, p.End)
			result.TodayElapsed = e * weight(today, now)
			result.Elapsed = between(p.Start, today) + result.TodayElapsed
			result.Remaining = (uToday-e)*weight(now, dayEnd) + after
			result.FromToday = uToday*weight(today, dayEnd) + after
			result.Total = result.Elapsed + result.Remaining
		}
	}
	result.RemainingHours = result.Remaining * schedule.HoursPerDay
	return result, true
}

// UnitsToReset returns R, the working units left until the reset, which needs
// only the reset and the schedule, not the period start (D-2.5). It is false
// for rolling hours or a missing reset; a reset already passed leaves zero.
func (p Period) UnitsToReset(now time.Time, loc *time.Location, schedule Schedule, workedHours *float64) (float64, bool) {
	if (p.Kind != BillingCycle && p.Kind != RollingDays) || p.End.IsZero() {
		return 0, false
	}
	if p.Kind == RollingDays {
		if !now.Before(p.End) {
			return 0, true
		}
		return p.rollingRemaining(now, loc, schedule, workedHours), true
	}
	today := DayStart(now, loc)
	if !today.Before(p.End) {
		return 0, true
	}
	return WorkingUnitsBetween(today, p.End, loc, schedule, nil) - todayElapsed(now, loc, schedule, workedHours), true
}

func todayElapsed(now time.Time, loc *time.Location, schedule Schedule, workedHours *float64) float64 {
	var elapsed float64
	if !schedule.Enabled {
		// The fraction of the local day, whose length is 23 or 25 hours when
		// daylight saving time changes (I-8: e never exceeds the day unit).
		day := DayStart(now, loc)
		elapsed = now.Sub(day).Hours() / AddDays(day, 1, loc).Sub(day).Hours()
	} else {
		unit := schedule.DayUnit(now, loc)
		if workedHours == nil || unit == 0 {
			elapsed = 0
		} else {
			elapsed = min(unit, max(2, *workedHours)/schedule.HoursPerDay)
		}
	}
	return elapsed
}

// rollingTodayElapsed is e for a rolling-days window (D-2.3): today's part
// inside the window worked so far, clipped to the window start and its end.
// Schedule disabled: the calendar fraction elapsed. Enabled: the activity span
// with the 2 h floor, 0 while no activity was seen, capped at today's part of
// the window.
func (p Period) rollingTodayElapsed(now time.Time, loc *time.Location, schedule Schedule, workedHours *float64) float64 {
	dayStart := DayStart(now, loc)
	if p.Start.After(dayStart) {
		dayStart = p.Start
	}
	var elapsed float64
	if !schedule.Enabled {
		elapsed = rollingUnitsBetween(dayStart, now, loc, schedule, nil)
	} else {
		if workedHours == nil {
			elapsed = 0
		} else {
			dayEnd := AddDays(now, 1, loc)
			if p.End.Before(dayEnd) {
				dayEnd = p.End
			}
			elapsed = min(rollingUnitsBetween(dayStart, dayEnd, loc, schedule, nil), max(2, *workedHours)/schedule.HoursPerDay)
		}
	}
	return elapsed
}

// rollingRemaining is R for a rolling-days window from now: what is left of
// today's part (D-2.3) plus the whole days after it.
func (p Period) rollingRemaining(now time.Time, loc *time.Location, schedule Schedule, workedHours *float64) float64 {
	dayStart := DayStart(now, loc)
	if p.Start.After(dayStart) {
		dayStart = p.Start
	}
	return rollingUnitsBetween(dayStart, p.End, loc, schedule, nil) - p.rollingTodayElapsed(now, loc, schedule, workedHours)
}

func rollingUnitsBetween(start, end time.Time, loc *time.Location, schedule Schedule, weight WeightFunc) float64 {
	var units float64
	for cursor := start; cursor.Before(end); {
		day, dayEnd := DayStart(cursor, loc), AddDays(cursor, 1, loc)
		next := dayEnd
		if end.Before(next) {
			next = end
		}
		// Weighted by the day's real length, 23 or 25 hours when daylight
		// saving time changes, so a day never counts more than its unit (I-8).
		units += applyWeight(weight, cursor, next,
			schedule.DayUnit(cursor, loc)*next.Sub(cursor).Hours()/dayEnd.Sub(day).Hours())
		cursor = next
	}
	return units
}

// RunOutDay returns the local day on which the working units from now,
// counted day by day (what is left of today, then each day's unit), first
// reach units: the run-out day of an over-use, units being its autonomy
// (D-3.32). It is false for rolling hours, a missing or passed reset, or units
// not reached before the reset.
func (p Period) RunOutDay(now time.Time, loc *time.Location, schedule Schedule, workedHours *float64, units float64) (time.Time, bool) {
	if (p.Kind != BillingCycle && p.Kind != RollingDays) || p.End.IsZero() || !now.Before(p.End) {
		return time.Time{}, false
	}
	end := p.End
	if p.Kind == BillingCycle {
		end = DayStart(end, loc)
	}
	today := DayStart(now, loc)
	var sum float64
	for day := today; day.Before(end); day = AddDays(day, 1, loc) {
		switch {
		case p.Kind == RollingDays:
			to := AddDays(day, 1, loc)
			if end.Before(to) {
				to = end
			}
			from := day
			if day.Equal(today) {
				if p.Start.After(day) {
					from = p.Start
				}
			}
			sum += rollingUnitsBetween(from, to, loc, schedule, nil)
			if day.Equal(today) {
				sum -= p.rollingTodayElapsed(now, loc, schedule, workedHours)
			}
		case day.Equal(today):
			sum += schedule.DayUnit(day, loc) - todayElapsed(now, loc, schedule, workedHours)
		default:
			sum += schedule.DayUnit(day, loc)
		}
		if sum >= units {
			return day, true
		}
	}
	return time.Time{}, false
}
