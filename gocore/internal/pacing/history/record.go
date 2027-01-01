// Package history records one account window's observations without I/O or a
// hidden clock. The caller owns persistence and serializes calls to Record.
package history

import (
	"math"
	"slices"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/pacing/quotaperiod"
)

// DailyPoint holds the last utilization of a local day and its fixed baseline.
// Day is the local day's first instant; quota values are percentage points at full precision.
type DailyPoint struct {
	Day          time.Time `json:"day"`
	Used         float64   `json:"used"`
	DayStartUsed float64   `json:"dayStartUsed"`
	// Reset is true when the window reset during the day (D-3.35): DayStartUsed
	// then belongs to the old window and Used to the new one.
	Reset bool `json:"reset,omitempty"`
	// Work is what the window would have consumed that day without offers
	// (#545): the sum over the reads of the increase since the previous read
	// times the factor in force at the read. It restarts like Used when the
	// window resets (D-3.35) and is absent when no offer was in force that
	// day, so a history recorded without offers is unchanged.
	Work *float64 `json:"work,omitempty"`
}

// Baseline is x0, what the current window had used at the start of the day: 0
// on a reset day (D-3.35).
func (p DailyPoint) Baseline() float64 {
	if p.Reset {
		return 0
	}
	return p.DayStartUsed
}

// Delta is the consumption of the day in pp (D-3.21). It is false on a reset
// day and on a drop: what was used before the reset is not known.
func (p DailyPoint) Delta() (float64, bool) {
	delta := p.Used - p.DayStartUsed
	if p.Reset || delta < 0 {
		return 0, false
	}
	return delta, true
}

// RawDelta is Used - Baseline(): on a reset day the new count since the
// reset, on any other day the day's delta, negative on a noise drop (D-3.38).
func (p DailyPoint) RawDelta() float64 {
	return p.Used - p.Baseline()
}

// WorkAt returns the day's work in today's percentage points (D-3.38): Work,
// or the raw delta when no offer was in force that day, over f0. On a reset
// day with a Work it is what the point says since the reset; ok is false when
// the day has nothing to say (no work and no attributable delta).
func (p DailyPoint) WorkAt(f0 float64) (float64, bool) {
	if p.Work != nil {
		return *p.Work / f0, true
	}
	delta, ok := p.Delta()
	if !ok {
		return 0, false
	}
	return delta / f0, true
}

// Reading is one timestamped utilization, including fresh readings with no rise.
type Reading struct {
	At   time.Time `json:"at"`
	Used float64   `json:"used"`
	// Factor is the offer factor in force at the read (#545), absent when 1.
	Factor *float64 `json:"factor,omitempty"`
}

// State belongs to a single account and quota window.
type State struct {
	DailyUsage    []DailyPoint `json:"dailyUsage"`
	RecentSamples []Reading    `json:"recentSamples"`
	// FactorChanges is the recorded step function of the offer factor in force
	// for the window (#546, D-3.40): the entries at or before the last read are
	// the past, the ones after it the changes known from that read's offers.
	// Omitted when empty, so a store without offers stays byte-identical.
	FactorChanges []quotaperiod.FactorChange `json:"factorChanges,omitempty"`
}

// Sample identifies an observation by its fetch timestamp, not its value.
// Fresh is false for cached values and responses retained after a fetch failure.
// Factor is the offer factor in force at the read (#545); zero or less means
// none (1). Future are the change points known from this read's offers after
// the read (#546): they become the recorded future of the timeline.
type Sample struct {
	At     time.Time
	Used   float64
	Fresh  bool
	Factor float64
	Future []quotaperiod.FactorChange
}

// PeriodInput supplies period facts without depending on a period package.
// Start is zero when unknown. PreviousAt and PreviousUsed describe the last
// observation of an earlier local day, including gaps in history; a zero
// PreviousAt means no earlier point. A drop of more than resetThreshold pp
// against PreviousUsed is a reset; a smaller drop is provider noise.
type PeriodInput struct {
	Start        time.Time
	PreviousAt   time.Time
	PreviousUsed float64
}

// resetThreshold is the drop in percentage points above which a lower value is a
// reset rather than provider noise (PACING §7, D-3.16).
const resetThreshold = 1.0

// thresholdTolerance absorbs float64 rounding in the subtraction, so that a drop
// of exactly 1 pp (2.24 -> 1.24 gives 1.0000000000000002) stays noise.
const thresholdTolerance = 1e-9

// Settings provides an explicit local calendar, retention and period context.
// Location must be non-nil and RetentionDays positive. Retention counts local
// calendar dates including today, without filling days that had no observation.
type Settings struct {
	Location      *time.Location
	RetentionDays int
	Period        PeriodInput
}

// Record returns the next state, preserving full precision and never modifying
// the input slices. Observations must have finite, normalized quota values and
// fetch timestamps no later than now. Only fresh observations newer than every
// retained sample are accepted (the caller serializes calls with increasing
// fetch timestamps: daily points carry no timestamp of their own); ignored
// observations do not even prune state.
// A day's baseline is set at creation and never changed: a reset during the day
// marks the point instead (DailyPoint.Reset).
func Record(state State, sample Sample, now time.Time, settings Settings) State {
	if !sample.Fresh {
		return state
	}
	for _, previous := range state.RecentSamples {
		if !sample.At.After(previous.At) {
			return state
		}
	}

	today := quotaperiod.DayStart(now, settings.Location)
	day := quotaperiod.DayStart(sample.At, settings.Location)
	dailyCutoff := quotaperiod.AddDays(today, 1-settings.RetentionDays, settings.Location)
	sampleCutoff := now.Add(-4 * time.Hour)
	if today.Before(sampleCutoff) {
		sampleCutoff = today
	}
	factor := sample.Factor
	if !(factor > 0) || math.IsInf(factor, 0) {
		factor = 1
	}

	next := State{
		DailyUsage:    make([]DailyPoint, 0, len(state.DailyUsage)+1),
		RecentSamples: make([]Reading, 0, len(state.RecentSamples)+1),
	}
	next.FactorChanges = recordFactors(state.FactorChanges, sample, len(state.DailyUsage) == 0, settings.Period.Start, dailyCutoff)
	found := false
	for _, point := range state.DailyUsage {
		if point.Day.Equal(day) {
			// The reset flag holds for the rest of the day (D-3.35), but the work
			// restarts only on the read that sees the reset.
			resetNow := resetSince(point.Used, state.RecentSamples, sample, settings.Period.Start)
			point.Work = recordWork(point, resetNow, sample, factor)
			point.Reset = point.Reset || resetNow
			point.Used = sample.Used
			found = true
		}
		if !point.Day.Before(dailyCutoff) {
			next.DailyUsage = append(next.DailyUsage, point)
		}
	}
	if !found && !day.Before(dailyCutoff) {
		point := DailyPoint{Day: day, Used: sample.Used, DayStartUsed: baseline(sample, day, settings)}
		point.Work = newDayWork(point, sample, factor)
		next.DailyUsage = append(next.DailyUsage, point)
	}
	for _, previous := range state.RecentSamples {
		if !previous.At.Before(sampleCutoff) {
			next.RecentSamples = append(next.RecentSamples, previous)
		}
	}
	if !sample.At.Before(sampleCutoff) {
		reading := Reading{At: sample.At, Used: sample.Used}
		if factor != 1 {
			reading.Factor = &factor
		}
		next.RecentSamples = append(next.RecentSamples, reading)
	}
	return next
}

// recordFactors writes the factor timeline on a fresh read (D-3.40): keep the
// entries at or before the read, add one at the read if the factor differs from
// the value the timeline has there, then the future changes known now from the
// offers. Pruned by the daily retention, always keeping the last entry before
// the cutoff. If the window has no daily point yet, the first entry is dated at
// the period's start when that is known. Nil when nothing is recorded, so a
// history without offers stays byte-identical.
func recordFactors(previous []quotaperiod.FactorChange, sample Sample, noDailyPoints bool, periodStart, dailyCutoff time.Time) []quotaperiod.FactorChange {
	factor := sample.Factor
	if !(factor > 0) || math.IsInf(factor, 0) {
		factor = 1
	}
	// Prune by the daily retention, always keeping the last entry before the cutoff.
	lastBefore := -1
	for i, c := range previous {
		if c.At.Before(dailyCutoff) {
			lastBefore = i
		}
	}
	var next []quotaperiod.FactorChange
	for i, c := range previous {
		if i != lastBefore && c.At.Before(dailyCutoff) {
			continue
		}
		if !c.At.After(sample.At) { // keep the entries at or before the read
			next = append(next, c)
		}
	}
	// The value the timeline has at the read: the last entry at or before it, 1 before the first.
	value := 1.0
	if len(next) > 0 {
		value = next[len(next)-1].Factor
	}
	if factor != value {
		at := sample.At
		if noDailyPoints && !periodStart.IsZero() {
			at = periodStart
		}
		entry := quotaperiod.FactorChange{At: at, Factor: factor}
		// Replaced only at the same instant; an earlier entry is kept, so an
		// unannounced end of an offer does not erase the offer's start.
		if len(next) > 0 && next[len(next)-1].At.Equal(at) {
			next[len(next)-1] = entry
		} else {
			next = append(next, entry)
		}
	}
	// Then the future changes known now from the offers.
	for _, c := range sample.Future {
		if c.At.After(sample.At) {
			next = append(next, c)
		}
	}
	slices.SortStableFunc(next, func(a, b quotaperiod.FactorChange) int { return a.At.Compare(b.At) })
	// A leading entry with factor 1 says what "before the first entry" already
	// says: dropped, so a window whose offers are all older than the retention
	// goes back to no field at all.
	for len(next) > 0 && next[0].Factor == 1 {
		next = next[1:]
	}
	if len(next) == 0 {
		return nil
	}
	return next
}

// recordWork returns the day's work after this read on an existing point
// (#545): the sum over the reads of the signed increase since the previous
// read times the factor in force at the read. The restart happens only when
// resetNow is true — the read that sees the reset (D-3.35), not every later
// read of the day, whose point.Reset flag stays set. Reads before the first
// one with an offer count as they are (factor 1), from the day's baseline. The
// pointer is set only when an offer was in force on some read of the day, so
// without offers the field stays absent.
//
// The signed balance is carried across the reads of the day, so that a noise
// oscillation (a drop under 1 pp and the rise back) nets to zero instead of
// adding work at every cycle; the day's total is floored at 0 where the
// accumulation starts (a new day's point, a reset), and is max(0, work) when
// read — flooring it on every read would lose the negative carry and count the
// rise back after every dip again.
func recordWork(point DailyPoint, resetNow bool, sample Sample, factor float64) *float64 {
	track := point.Work != nil || factor != 1
	if !track {
		return nil
	}
	reference := point.Used // the previous read of the day
	if resetNow {
		reference = 0 // the window restarted: everything since the reset counts
	}
	work := (sample.Used - reference) * factor // the signed delta times the factor
	if !resetNow {
		if point.Work != nil {
			work += *point.Work
		} else {
			work += point.Used - point.Baseline() // the earlier reads of the day had factor 1
		}
	}
	if work < 0 && (resetNow || point.Work == nil) {
		work = 0 // floor the day's total at 0 where the accumulation starts
	}
	return &work
}

// newDayWork is recordWork for the day's first point: the increase is from the
// day's baseline, which the caller just set; the total is floored at 0.
func newDayWork(point DailyPoint, sample Sample, factor float64) *float64 {
	if factor == 1 {
		return nil
	}
	work := (sample.Used - point.DayStartUsed) * factor
	if work < 0 {
		work = 0
	}
	return &work
}

// resetSince reports whether the window reset between the day's previous read,
// which left used, and sample (D-3.35): the value dropped, or a new period
// started in between, which shows also when the new count is already higher.
// With nothing used before there is nothing to reset: a provider may report an
// unused window as starting at every read. While a window is in use the adapter
// must report the provider's own reset time: one derived from the read's time
// would look like a new period at every read.
func resetSince(used float64, samples []Reading, sample Sample, periodStart time.Time) bool {
	if used <= 0 {
		return false
	}
	if used-sample.Used > resetThreshold+thresholdTolerance {
		return true
	}
	var previousAt time.Time
	for _, previous := range samples {
		if previous.At.After(previousAt) {
			previousAt = previous.At
		}
	}
	return !previousAt.IsZero() && previousAt.Before(periodStart) && !periodStart.After(sample.At)
}

func baseline(sample Sample, day time.Time, settings Settings) float64 {
	period := settings.Period
	if period.PreviousAt.IsZero() {
		if !period.Start.IsZero() && !period.Start.After(sample.At) &&
			quotaperiod.DayStart(period.Start, settings.Location).Equal(day) {
			return 0
		}
		return sample.Used
	}
	if period.PreviousAt.Before(period.Start) || period.PreviousUsed-sample.Used > resetThreshold+thresholdTolerance {
		return 0
	}
	return period.PreviousUsed
}

// NewSettings builds the Settings for a Record call: the calendar, the
// retention and the period context (start, plus the last point of an earlier
// local day, whose time is not stored — the end of its day stands for it, so
// "before the period start" compares days). Shared by the refresh loop and the
// snapshot builder so the two copies cannot drift apart (#362).
func NewSettings(location *time.Location, retentionDays int, periodStart time.Time, dailyUsage []DailyPoint, at time.Time) Settings {
	settings := Settings{Location: location, RetentionDays: retentionDays}
	settings.Period.Start = periodStart
	today := quotaperiod.DayStart(at, location)
	var previous *DailyPoint
	for i, point := range dailyUsage {
		if point.Day.Before(today) && (previous == nil || point.Day.After(previous.Day)) {
			previous = &dailyUsage[i]
		}
	}
	if previous != nil {
		settings.Period.PreviousAt = quotaperiod.AddDays(previous.Day, 1, location).Add(-time.Nanosecond)
		settings.Period.PreviousUsed = previous.Used
	}
	return settings
}
