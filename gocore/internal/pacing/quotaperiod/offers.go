package quotaperiod

import (
	"slices"
	"time"
)

// FactorChange is one instant at which the offer factor in force for a window
// changes (#546): from At on, the factor is Factor. Recorded in the window's
// history (history.State.FactorChanges); the zero Factor is not used, the
// factor before the first entry is 1.
type FactorChange struct {
	At     time.Time `json:"at"`
	Factor float64   `json:"factor"`
}

// WeightFunc multiplies the units of the calendar part [a, b) by its mean
// weight (D-3.37); nil means no weighting, the plain bit-identical path (I-13).
type WeightFunc func(a, b time.Time) float64

// Timeline is the step function f(t) of the offer factor in force for a window
// (#546, D-3.36): the recorded changes of the past up to now plus the change
// points recomputed from the offers after now. The zero value has no changes:
// f is 1 everywhere and every weight is 1.
type Timeline struct {
	changes []FactorChange // sorted by At
}

// NewTimeline builds the timeline at now: recorded are the entries of the
// window's history (only those at or before now count as the past), future are
// the change points recomputed from the offers in hand after now. f0 is the
// factor in force now from the offers in hand: when the recorded past says
// another value at now (a stale read, or a manual offer added between two
// reads), an entry {now, f0} is added, so the timeline holds f0 from now on.
func NewTimeline(recorded []FactorChange, now time.Time, future []FactorChange, f0 float64) Timeline {
	changes := make([]FactorChange, 0, len(recorded)+len(future)+1)
	for _, c := range recorded {
		if !c.At.After(now) {
			changes = append(changes, c)
		}
	}
	if t := (Timeline{changes: changes}); t.FactorAt(now) != f0 {
		changes = append(changes, FactorChange{At: now, Factor: f0})
	}
	changes = append(changes, future...)
	slices.SortStableFunc(changes, func(a, b FactorChange) int { return a.At.Compare(b.At) })
	return Timeline{changes: changes}
}

// FactorAt returns f(at), the factor in force at at: the last change at or
// before it, 1 before the first (D-3.36).
func (t Timeline) FactorAt(at time.Time) float64 {
	factor := 1.0
	for _, c := range t.changes {
		if c.At.After(at) {
			break
		}
		factor = c.Factor
	}
	return factor
}

// FactorBefore returns the factor in force just before at: the last change
// strictly before it, 1 before the first (D-3.39: the last weight of a window
// is the one just before its reset, not f(reset)).
func (t Timeline) FactorBefore(at time.Time) float64 {
	factor := 1.0
	for _, c := range t.changes {
		if !c.At.Before(at) {
			break
		}
		factor = c.Factor
	}
	return factor
}

// Empty reports whether the timeline has no change: the plain path (I-13).
func (t Timeline) Empty() bool {
	return len(t.changes) == 0
}

// constantOver reports whether f is f0 on the whole of [a, b): no change
// strictly inside (a, b) leads to a factor other than f0, and f(a) is already
// f0. Changes at a or at b do not count: at a f is already the in-window
// factor, at b it is past the span (an offer ending exactly at the reset
// covers the whole window, I-14); a change to f0 itself (the {now, f0} entry
// of NewTimeline) does not count either.
func (t Timeline) constantOver(a, b time.Time, f0 float64) bool {
	if t.FactorAt(a) != f0 {
		return false
	}
	for _, c := range t.changes {
		if c.At.After(a) && c.At.Before(b) && c.Factor != f0 {
			return false
		}
	}
	return true
}

// Weight returns the mean-weight function of the timeline for factor f0 over
// [start, end), or nil when f is f0 on the whole span: every weight is 1 there
// and the caller takes the plain code path so the numbers stay bit-identical
// (I-13, I-14).
func (t Timeline) Weight(start, end time.Time, f0 float64) WeightFunc {
	if t.constantOver(start, end, f0) {
		return nil
	}
	return func(a, b time.Time) float64 { return t.MeanWeight(a, b, f0) }
}

// MeanWeight returns the mean of w(t) = f0 / f(t) over [a, b) (D-3.37): f0
// when the timeline is empty (f is 1 everywhere) or the span is empty.
// Durations are accumulated in nanoseconds, exact in float64, so a constant
// factor gives exactly 1.
func (t Timeline) MeanWeight(a, b time.Time, f0 float64) float64 {
	total := b.Sub(a)
	if len(t.changes) == 0 || total <= 0 {
		return f0
	}
	var weighted float64
	cursor := a
	for _, c := range t.changes {
		if !c.At.After(a) {
			continue
		}
		if !c.At.Before(b) {
			break
		}
		segment := c.At.Sub(cursor)
		weighted += float64(segment) * (f0 / t.FactorAt(cursor))
		cursor = c.At
	}
	weighted += float64(b.Sub(cursor)) * (f0 / t.FactorAt(cursor))
	return weighted / float64(total)
}

// WeightedHours returns the integral of w over [a, b) in hours: the weighted
// hours of a rolling-hours window (D-3.39). With a constant factor it equals
// f0 x b.Sub(a).Hours(), exactly 1 x that when f0 = 1.
func (t Timeline) WeightedHours(a, b time.Time, f0 float64) float64 {
	if len(t.changes) == 0 || !a.Before(b) {
		return f0 * b.Sub(a).Hours()
	}
	return t.MeanWeight(a, b, f0) * b.Sub(a).Hours()
}

// HoursUntilWeighted returns the real hours from a until the integral of w
// over [a, t] reaches target (in weighted hours) (D-3.39): it walks the change
// points inside [a, end] and, past the reset, keeps the last weight just
// before it, in the closed form — never +Inf. With no change inside (a, end)
// the weight is 1 everywhere and it is target itself, bit-identical to the
// plain path (I-13, I-14).
func (t Timeline) HoursUntilWeighted(a, end time.Time, f0, target float64) float64 {
	if target <= 0 {
		return 0
	}
	if t.constantOver(a, end, f0) {
		return target
	}
	// Accumulate in nanoseconds, exact in float64; the target is in hours.
	targetNS := target * float64(time.Hour)
	wEnd := f0 / t.FactorBefore(end)
	var elapsedNS, accWeighted float64
	cursor := a
	bounds := make([]time.Time, 0, len(t.changes)+1)
	for _, c := range t.changes {
		if c.At.After(a) && c.At.Before(end) {
			bounds = append(bounds, c.At)
		}
	}
	bounds = append(bounds, end)
	for _, bound := range bounds {
		segment := bound.Sub(cursor)
		weight := f0 / t.FactorAt(cursor)
		weighted := float64(segment) * weight
		accWeighted += weighted
		if accWeighted >= targetNS {
			remaining := targetNS - (accWeighted - weighted)
			return (elapsedNS + float64(segment)*(remaining/weighted)) / float64(time.Hour)
		}
		elapsedNS += float64(segment)
		cursor = bound
	}
	// Past the reset the weight stays the last one just before it.
	return (elapsedNS + (targetNS-accWeighted)/wEnd) / float64(time.Hour)
}

// AutonomyUnits walks the real working units of a day-based window from now
// until the weighted units reach target (in weighted units) and returns the
// real units a (D-3.10 with offers, D-3.39). The walk covers only the parts
// inside the window — for a billing cycle the day of the reset does not count,
// W truncates to midnight like RunOutDay — and past the reset it is the closed
// form a = real so far + (target − weighted so far) / last weight, with the
// last weight just before the reset: finite even when the schedule has no
// working day left. With no change inside (now, end) it is target itself, the
// unweighted autonomy, bit-identical (I-13, I-14).
func (p Period) AutonomyUnits(now time.Time, loc *time.Location, schedule Schedule, worked *float64, tl Timeline, f0, target float64) float64 {
	if target <= 0 {
		return 0
	}
	walkEnd := p.End
	if p.Kind == BillingCycle {
		walkEnd = DayStart(p.End, loc)
	}
	if p.End.IsZero() || tl.constantOver(now, p.End, f0) {
		return target
	}
	wEnd := f0 / tl.FactorBefore(p.End)
	weight := func(a, b time.Time) float64 { return tl.MeanWeight(a, b, f0) }
	today := DayStart(now, loc)
	var accReal, accWeighted float64
	for day := today; day.Before(walkEnd); day = AddDays(day, 1, loc) {
		dayEnd := AddDays(day, 1, loc)
		if walkEnd.Before(dayEnd) {
			dayEnd = walkEnd
		}
		var part, weighted float64
		switch p.Kind {
		case RollingDays:
			from := day
			if p.Start.After(from) {
				from = p.Start
			}
			if !from.Before(dayEnd) {
				continue
			}
			part = rollingUnitsBetween(from, dayEnd, loc, schedule, nil)
			if day.Equal(today) {
				// The rest of today stands for [now, dayEnd): the worked-based e
				// removed from the day's part, at the mean weight over [now, dayEnd).
				e := p.rollingTodayElapsed(now, loc, schedule, worked)
				part -= e
				weighted = part * weight(now, dayEnd)
			} else {
				weighted = part * weight(from, dayEnd)
			}
		default:
			part = schedule.DayUnit(day, loc)
			if day.Equal(today) {
				e := todayElapsed(now, loc, schedule, worked)
				part -= e
				weighted = part * weight(now, dayEnd)
			} else {
				weighted = part * weight(day, dayEnd)
			}
		}
		if part < 0 {
			part = 0
		}
		if weighted < 0 {
			weighted = 0
		}
		if part > 0 || weighted > 0 {
			accWeighted += weighted
			if accWeighted >= target && weighted > 0 {
				return accReal + part*(target-(accWeighted-weighted))/weighted
			}
			accReal += part
		}
	}
	// Past the reset: the closed form at the last weight just before it.
	return accReal + (target-accWeighted)/wEnd
}
