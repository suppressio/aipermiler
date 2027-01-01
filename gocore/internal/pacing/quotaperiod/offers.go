package quotaperiod

import (
	"math"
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
// the change points recomputed from the offers in hand after now.
func NewTimeline(recorded []FactorChange, now time.Time, future []FactorChange) Timeline {
	changes := make([]FactorChange, 0, len(recorded)+len(future))
	for _, c := range recorded {
		if !c.At.After(now) {
			changes = append(changes, c)
		}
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

// Empty reports whether the timeline has no change: the plain path (I-13).
func (t Timeline) Empty() bool {
	return len(t.changes) == 0
}

// Weight returns the mean-weight function of the timeline for factor f0, or
// nil when the timeline is empty, so the caller takes the plain code path
// and the numbers stay bit-identical (I-13).
func (t Timeline) Weight(f0 float64) WeightFunc {
	if t.Empty() {
		return nil
	}
	return func(a, b time.Time) float64 { return t.MeanWeight(a, b, f0) }
}

// MeanWeight returns the mean of w(t) = f0 / f(t) over [a, b) (D-3.37): 1 when
// the timeline is empty or the span is empty. Durations are accumulated in
// nanoseconds, exact in float64, so a constant factor gives exactly 1.
func (t Timeline) MeanWeight(a, b time.Time, f0 float64) float64 {
	total := b.Sub(a)
	if len(t.changes) == 0 || total <= 0 {
		return 1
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
// b.Sub(a).Hours() exactly.
func (t Timeline) WeightedHours(a, b time.Time, f0 float64) float64 {
	if len(t.changes) == 0 || !a.Before(b) {
		return b.Sub(a).Hours()
	}
	return t.MeanWeight(a, b, f0) * b.Sub(a).Hours()
}

// HoursUntilWeighted returns the real hours from a until the integral of w
// over [a, t] reaches target (in weighted hours), walking the change points and,
// past end, keeping the last weight (D-3.39). With no changes it is target.
func (t Timeline) HoursUntilWeighted(a, end time.Time, f0, target float64) float64 {
	if target <= 0 {
		return 0
	}
	if len(t.changes) == 0 {
		return target
	}
	// Accumulate in nanoseconds, exact in float64; the target is in hours.
	targetNS := target * float64(time.Hour)
	wEnd := f0 / t.FactorAt(end)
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
	// Past the reset the weight stays the last one.
	return (elapsedNS + (targetNS-accWeighted)/wEnd) / float64(time.Hour)
}

// AutonomyUnits walks the real working units of a day-based window from now
// until the weighted units reach target (in weighted units), past the reset
// with the last weight, and returns the real units a (D-3.10 with offers,
// D-3.39). With a nil weight it is target itself, the unweighted autonomy.
// It returns +Inf when the schedule never reaches the target (all days off).
func (p Period) AutonomyUnits(now time.Time, loc *time.Location, schedule Schedule, worked *float64, tl Timeline, f0, target float64) float64 {
	if target <= 0 {
		return 0
	}
	weight := tl.Weight(f0)
	if weight == nil {
		return target
	}
	if p.End.IsZero() {
		return math.Inf(1)
	}
	wEnd := f0 / tl.FactorAt(p.End)
	today := DayStart(now, loc)
	var accReal, accWeighted float64
	for day := today; ; day = AddDays(day, 1, loc) {
		var part, weighted float64
		switch {
		case !day.Before(p.End):
			// Past the reset: whole days at the last weight.
			part = schedule.DayUnit(day, loc)
			weighted = part * wEnd
		case p.Kind == RollingDays:
			from := day
			if day.Equal(today) && p.Start.After(day) {
				from = p.Start
			}
			to := AddDays(day, 1, loc)
			if p.End.Before(to) {
				to = p.End
			}
			if !from.Before(to) {
				continue
			}
			part = rollingUnitsBetween(from, to, loc, schedule, nil)
			weighted = rollingUnitsBetween(from, to, loc, schedule, weight)
			if day.Equal(today) {
				e := p.rollingTodayElapsed(now, loc, schedule, worked, nil)
				part -= e
				weighted -= e * weight(from, now)
			}
		default:
			part = schedule.DayUnit(day, loc)
			weighted = part * weight(day, AddDays(day, 1, loc))
			if day.Equal(today) {
				e := todayElapsed(now, loc, schedule, worked, nil)
				part -= e
				weighted -= e * weight(day, now)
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
		if day.Sub(today) > 100000*24*time.Hour {
			return math.Inf(1) // never reached: the schedule has no working day left
		}
	}
}
