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
// bounds to local midnight. This is W for billing cycles (D-2.2).
func WorkingUnitsBetween(start, end time.Time, loc *time.Location, schedule Schedule) float64 {
	end = localDay(end, loc)
	var units float64
	// Iterate calendar dates, not normalized midnights: when midnight does not
	// exist (DST at midnight, #363), localDay normalizes to the previous day and
	// AddDate on it counts a day twice. Noon always exists, so DayUnit reads the
	// correct weekday and DayKey.
	y, m, d := start.In(loc).Date()
	for {
		dayStart := time.Date(y, m, d, 0, 0, 0, 0, loc)
		if !dayStart.Before(end) {
			break
		}
		units += schedule.DayUnit(time.Date(y, m, d, 12, 0, 0, 0, loc), loc)
		next := time.Date(y, m, d+1, 12, 0, 0, 0, loc)
		y, m, d = next.In(loc).Date()
	}
	return units
}

// DayUnitInside is the working unit a local day counts for in this period (D-3.7,
// D-3.23): on a rolling-days window with a known start, only its part inside the
// window, Wᵣ(max(start, day), min(end, day + 1)) (D-2.2), so the day the window
// started weighs the hours after the start, the day it resets the hours before
// the reset (#329), and a day outside it 0 (HYP#78). Otherwise the whole day's
// unit.
func (p Period) DayUnitInside(day time.Time, loc *time.Location, schedule Schedule) float64 {
	start := localDay(day, loc)
	if p.Kind != RollingDays || p.Start.IsZero() {
		return schedule.DayUnit(start, loc)
	}
	end := start.AddDate(0, 0, 1)
	if !p.End.IsZero() && p.End.Before(end) {
		end = p.End
	}
	if p.Start.After(start) {
		start = p.Start
	}
	if !start.Before(end) {
		return 0
	}
	return rollingUnitsBetween(start, end, loc, schedule)
}

// UnitsFrom is the working units from the start of a local day to the reset:
// on a rolling-days window with a known start Wᵣ(max(start, day), end), the
// part of each day inside the window (D-2.2, #329); otherwise whole local days,
// W(day, end). Zero without a reset or past it.
func (p Period) UnitsFrom(day time.Time, loc *time.Location, schedule Schedule) float64 {
	if p.End.IsZero() {
		return 0
	}
	from := localDay(day, loc)
	if p.Kind != RollingDays || p.Start.IsZero() {
		return WorkingUnitsBetween(from, p.End, loc, schedule)
	}
	if p.Start.After(from) {
		from = p.Start
	}
	return rollingUnitsBetween(from, p.End, loc, schedule)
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
func (p Period) Units(now time.Time, loc *time.Location, schedule Schedule, workedHours *float64) (WorkingUnits, bool) {
	if (p.Kind != BillingCycle && p.Kind != RollingDays) || p.Start.IsZero() || p.End.IsZero() {
		return WorkingUnits{}, false
	}
	between := WorkingUnitsBetween
	if p.Kind == RollingDays {
		between = rollingUnitsBetween
	}
	result := WorkingUnits{Total: between(p.Start, p.End, loc, schedule)}
	today := localDay(now, loc)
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
		if p.Kind == RollingDays {
			dayStart := today
			if p.Start.After(dayStart) {
				dayStart = p.Start
			}
			result.FromToday = between(dayStart, p.End, loc, schedule)
			result.TodayElapsed = p.rollingTodayElapsed(now, loc, schedule, workedHours)
			result.Elapsed = between(p.Start, dayStart, loc, schedule) + result.TodayElapsed
			result.Remaining = result.FromToday - result.TodayElapsed
		} else {
			result.TodayElapsed = todayElapsed(now, loc, schedule, workedHours)
			result.FromToday = between(today, p.End, loc, schedule)
			result.Elapsed = between(p.Start, today, loc, schedule) + result.TodayElapsed
			result.Remaining = result.FromToday - result.TodayElapsed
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
	today := localDay(now, loc)
	if !today.Before(p.End) {
		return 0, true
	}
	return WorkingUnitsBetween(today, p.End, loc, schedule) - todayElapsed(now, loc, schedule, workedHours), true
}

func todayElapsed(now time.Time, loc *time.Location, schedule Schedule, workedHours *float64) float64 {
	if !schedule.Enabled {
		// The fraction of the local day, whose length is 23 or 25 hours when
		// daylight saving time changes (I-8: e never exceeds the day unit).
		day := localDay(now, loc)
		return now.Sub(day).Hours() / day.AddDate(0, 0, 1).Sub(day).Hours()
	}
	unit := schedule.DayUnit(now, loc)
	if workedHours == nil || unit == 0 {
		return 0
	}
	return min(unit, max(2, *workedHours)/schedule.HoursPerDay)
}

// rollingTodayElapsed is e for a rolling-days window (D-2.3): today's part
// inside the window worked so far, clipped to the window start and its end.
// Schedule disabled: the calendar fraction elapsed. Enabled: the activity span
// with the 2 h floor, 0 while no activity was seen, capped at today's part of
// the window.
func (p Period) rollingTodayElapsed(now time.Time, loc *time.Location, schedule Schedule, workedHours *float64) float64 {
	dayStart := localDay(now, loc)
	if p.Start.After(dayStart) {
		dayStart = p.Start
	}
	if !schedule.Enabled {
		return rollingUnitsBetween(dayStart, now, loc, schedule)
	}
	if workedHours == nil {
		return 0
	}
	dayEnd := localDay(now, loc).AddDate(0, 0, 1)
	if p.End.Before(dayEnd) {
		dayEnd = p.End
	}
	return min(rollingUnitsBetween(dayStart, dayEnd, loc, schedule), max(2, *workedHours)/schedule.HoursPerDay)
}

// rollingRemaining is R for a rolling-days window from now: what is left of
// today's part (D-2.3) plus the whole days after it.
func (p Period) rollingRemaining(now time.Time, loc *time.Location, schedule Schedule, workedHours *float64) float64 {
	dayStart := localDay(now, loc)
	if p.Start.After(dayStart) {
		dayStart = p.Start
	}
	return rollingUnitsBetween(dayStart, p.End, loc, schedule) - p.rollingTodayElapsed(now, loc, schedule, workedHours)
}

func rollingUnitsBetween(start, end time.Time, loc *time.Location, schedule Schedule) float64 {
	var units float64
	for cursor := start; cursor.Before(end); {
		// Calendar date of cursor and the real start of the next calendar date.
		// Midnight may not exist (DST at midnight, #363): time.Date normalizes,
		// and AddDate on the normalized time can stall the loop forever.
		y, m, d := cursor.In(loc).Date()
		dayStart := time.Date(y, m, d, 0, 0, 0, 0, loc)
		dayEnd := time.Date(y, m, d+1, 0, 0, 0, 0, loc)
		next := dayEnd
		if end.Before(next) {
			next = end
		}
		if !next.After(cursor) {
			// Normalization left no room to advance: step an hour to unstick (#363).
			next = cursor.Add(time.Hour)
			if end.Before(next) {
				next = end
			}
		}
		// Weighted by the day's real length, 23 or 25 hours when daylight
		// saving time changes, so a day never counts more than its unit (I-8).
		dayLen := dayEnd.Sub(dayStart).Hours()
		if dayLen <= 0 {
			dayLen = 24 // defensive: never divide by zero
		}
		units += schedule.DayUnit(cursor, loc) * next.Sub(cursor).Hours() / dayLen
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
		end = localDay(end, loc)
	}
	today := localDay(now, loc)
	var sum float64
	for day := today; day.Before(end); day = day.AddDate(0, 0, 1) {
		switch {
		case p.Kind == RollingDays:
			to := day.AddDate(0, 0, 1)
			if end.Before(to) {
				to = end
			}
			from := day
			if day.Equal(today) {
				if p.Start.After(day) {
					from = p.Start
				}
			}
			sum += rollingUnitsBetween(from, to, loc, schedule)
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
