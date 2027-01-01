// Package snapshot builds the whole pacing snapshot of one account from the
// stored history, the provider response, the settings and now, and returns the
// history update to persist (docs/PACING.md §7, #75). It is composition only:
// every quantity comes from the pacing packages (quotaperiod, history, pace,
// outlook, advice, insights); nothing here computes pacing of its own.
//
// Values are exact (I-4): nothing is rounded here, the client rounds when it
// shows a value. Undefined values are reported with an explicit flag or a nil
// pointer, never as 0 (I-5). It is pure: no I/O and no hidden clock.
package snapshot

import (
	"cmp"
	"maps"
	"math"
	"slices"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/pacing/advice"
	"github.com/suppressio/aipermiler/gocore/internal/pacing/history"
	"github.com/suppressio/aipermiler/gocore/internal/pacing/insights"
	"github.com/suppressio/aipermiler/gocore/internal/pacing/outlook"
	"github.com/suppressio/aipermiler/gocore/internal/pacing/pace"
	"github.com/suppressio/aipermiler/gocore/internal/pacing/quotaperiod"
	"github.com/suppressio/aipermiler/gocore/internal/usage"
)

// Window is one quota window of the provider response (contract v1).
type Window struct {
	ID   string
	Kind quotaperiod.Kind
	// Length is in hours, days or months according to Kind; 0 is unknown.
	Length int
	Unit   pace.Unit
	Used   float64
	// Total is the quota of a count window; 0 or less is none.
	Total float64
	// ResetsAt is zero when the provider gives no reset.
	ResetsAt time.Time
}

// Response is a provider read of one account.
type Response struct {
	Windows []Window
	// Offers are the provider's offers of this read (#545).
	Offers []usage.Offer
	// SubscriptionRenewsAt is zero when the provider does not report it.
	SubscriptionRenewsAt time.Time
	// FetchedAt is when the values were read; Fresh is false for last known
	// values shown again after a failed or skipped fetch: they are never
	// recorded (D4, I-12).
	FetchedAt time.Time
	Fresh     bool
}

// Settings are the account's settings and the view's choices.
type Settings struct {
	Location *time.Location
	Schedule quotaperiod.Schedule
	// Renewal is the manual renewal day, the last fallback of a billing cycle.
	Renewal quotaperiod.RenewalRule
	// RetentionDays of the daily points; 0 or less is defaultRetentionDays.
	RetentionDays int
	// ChartDays is 7 or 30: the chart and the rating span (D-3.22, D-3.23).
	ChartDays int
	// FirstSession is the start of today's first local Claude Code session,
	// zero when unknown (D-3.3).
	FirstSession time.Time
	// LocalTokens are the local Claude Code output tokens per local day, for
	// the local insights (§3.15); nil when the account does not count them
	// (opt-in): no yield and no cause then.
	LocalTokens []insights.Tokens
	// TipDraw in [0, 1) picks one tip among the candidates (§3.14).
	TipDraw float64
}

// Input is everything the snapshot is built from. History is per window id
// and is never modified.
type Input struct {
	History  map[string]history.State
	Response Response
	// ManualOffers are the account's manual offers (#545): a provider offer
	// wins over them on the same window.
	ManualOffers []usage.Offer
	Settings     Settings
	Now          time.Time
}

// Result is the snapshot and the history to persist in place of the input one.
type Result struct {
	Account Account
	History map[string]history.State
}

// Account is the snapshot of every window, in the response order.
type Account struct {
	Windows []WindowSnapshot
	// Critical is the index of the window the widget opens on, -1 without
	// windows (§3.10, V-12).
	Critical int
}

// WindowSnapshot holds every reading of one window. A nil pointer or a false
// Has flag is an undefined value, hidden by the client.
type WindowSnapshot struct {
	ID string
	// Offer is the offer in force now for the window (usage.OfferAt, #548):
	// the one the service reports as pacing.windows[].offer. nil when none.
	Offer *usage.Offer
	// Used is x (D-3.1), not clamped; HasUsed is false without a utilization
	// (a count window without total, E14): only the readings that do not
	// depend on it stay defined (days and working units to the reset, chart).
	Used      float64
	HasUsed   bool
	Remaining float64
	// Period is zero when it cannot be resolved.
	Period quotaperiod.Period
	// Units are the working units of a day-based window with known bounds.
	Units *quotaperiod.WorkingUnits
	// DaysToReset are calendar days for billing cycles, 24 h days otherwise.
	DaysToReset    float64
	HasDaysToReset bool
	// UnitsToReset is R, defined with a known reset even without a period
	// start (the summary needs the start, R does not).
	UnitsToReset    float64
	HasUnitsToReset bool
	Efficiency      float64
	HasEfficiency   bool
	// PacePercent is π (D-3.30), shown in place of the efficiency since HYP#67.
	PacePercent    float64
	HasPacePercent bool
	// Baseline is today's x0 (§7), 0 after a reset during the day (D-3.35).
	Baseline    float64
	HasBaseline bool
	// UsedToday is defined with a baseline (D-3.16).
	UsedToday    float64
	HasUsedToday bool
	// TodayBudget is B (D-3.15); PaceAlert is D-3.17.
	TodayBudget    float64
	HasTodayBudget bool
	PaceAlert      bool
	Redistribution *outlook.Redistribution
	Summary        *outlook.Summary
	Hourly         *outlook.Hourly
	// InstantPace is v (D-3.11).
	InstantPace    float64
	HasInstantPace bool
	// Trend is the instant trend (D-3.28), only on a fresh read.
	Trend    pace.Trend
	HasTrend bool
	// Ceiling is C (D-3.12), Target is T (D-3.13).
	Ceiling    float64
	HasCeiling bool
	Target     float64
	HasTarget  bool
	// Gauge is g(v, T) (D-3.14), defined with a target; no measured pace is 0.
	Gauge    float64
	HasGauge bool
	// IdealUsed is x* (D-3.29), defined with a known period and a reset still
	// ahead: the ideal of the main value's colour and its marker (§3.18).
	IdealUsed    float64
	HasIdealUsed bool
	// Overuse is the over-use of the window (D-3.31) and RunsOutAt its
	// run-out moment (D-3.32): the start of the local day on a day-based
	// window, the instant on a rolling-hours one. Underuse is D-3.33.
	Overuse   *outlook.Overuse
	RunsOutAt time.Time
	Underuse  *outlook.Underuse
	// AlmostOut is D-3.34, on every window with a utilization.
	AlmostOut bool
	Judgement outlook.Judgement
	Chart     []advice.Slot
	Stats     advice.Stats
	Rating    *advice.Rating
	Tip       *advice.Tip
	// Yield (D-3.26) and Cause (D-3.27) are the local insights of a day-based
	// window, nil without local tokens or below their thresholds (I-5).
	Yield *insights.Yield
	Cause *insights.Cause
}

// defaultRetentionDays matches the store's default (internal/store).
const defaultRetentionDays = 90

// Build composes the snapshot (§3, §7). The history of each window with a
// utilization goes through history.Record, its single writer (I-12); the rest
// of the input history is copied unchanged.
func Build(in Input) Result {
	next := maps.Clone(in.History)
	if next == nil {
		next = map[string]history.State{}
	}
	account := Account{Windows: make([]WindowSnapshot, 0, len(in.Response.Windows)), Critical: -1}
	for _, w := range in.Response.Windows {
		snap, state, recorded := buildWindow(in, w)
		if recorded {
			next[w.ID] = state
		}
		account.Windows = append(account.Windows, snap)
	}
	account.Critical = Critical(account.Windows)
	return Result{Account: account, History: next}
}

func buildWindow(in Input, w Window) (WindowSnapshot, history.State, bool) {
	snap := WindowSnapshot{ID: w.ID, Offer: usage.OfferAt(in.Response.Offers, in.ManualOffers, w.ID, in.Now)}
	x, ok := pace.Used(w.Used, w.Total, w.Unit)
	if !ok {
		snap.Judgement = outlook.Judgement{Verdict: outlook.NoPacing}
		withoutUtilization(&snap, in, w)
		return snap, history.State{}, false
	}
	snap.Used, snap.HasUsed, snap.Remaining = x, true, pace.Remaining(x)
	snap.AlmostOut = outlook.AlmostOut(x)

	set, loc, now := in.Settings, in.Settings.Location, in.Now
	period, err := quotaperiod.ResolvePeriod(
		quotaperiod.Window{Kind: w.Kind, Length: w.Length, ResetsAt: w.ResetsAt},
		in.Response.SubscriptionRenewsAt, set.Renewal, now, loc)
	if err != nil {
		period = quotaperiod.Period{Kind: w.Kind}
	}
	snap.Period = period

	state := record(in, w, x)
	// The offer timeline of the window at now: the recorded past up to now plus
	// the future recomputed from the offers in hand (D-3.36), also on a stale
	// read; f0 is the factor in force now.
	timeline, f0 := windowTimeline(in, w, state, now)
	// The weight over the window's span: nil when no change lies inside it, so
	// the plain path runs and the numbers stay bit-identical (I-13, I-14).
	spanStart := period.Start
	if spanStart.IsZero() {
		spanStart = now
	}
	weight := timeline.Weight(spanStart, period.End, f0)

	today := quotaperiod.DayStart(now, loc)
	var recorded float64 // the morning's baseline, also on a reset day
	for _, point := range state.DailyUsage {
		if point.Day.Equal(today) {
			snap.Baseline, snap.HasBaseline = point.Baseline(), true
			recorded = point.DayStartUsed
		}
	}
	if snap.HasBaseline {
		snap.UsedToday, snap.HasUsedToday = outlook.UsedToday(x, snap.Baseline), true
	}
	snap.InstantPace, snap.HasInstantPace = pace.InstantPaceAt(state.RecentSamples, now, f0)
	if in.Response.Fresh {
		snap.Trend, snap.HasTrend = pace.InstantTrendAt(state.RecentSamples, now, f0)
	}
	// Forward-looking values, days to reset included, need a reset still
	// ahead (I-6, D5, E5): a passed reset is not "today".
	resetAhead := !period.End.IsZero() && period.End.After(now)
	if resetAhead {
		snap.DaysToReset, snap.HasDaysToReset = period.DaysUntilReset(now, loc)
	}

	if w.Kind == quotaperiod.RollingHours {
		rollingHours(&snap, period, w.Length, now, timeline, f0, weight)
		snap.Judgement = outlook.Judge(outlook.VerdictInput{Used: x, Hourly: snap.Hourly})
		return snap, state, true
	}

	var baseline *float64
	if snap.HasBaseline {
		// The day's first sample was read before a reset (D-3.35).
		baseline = &recorded
	}
	var worked *float64
	if span, ok := pace.TodayActivity(state.RecentSamples, baseline, set.FirstSession, now, loc); ok {
		hours := span.Hours()
		worked = &hours
	}
	set.Schedule = withDaysOffWorked(set.Schedule, state.DailyUsage, period, worked, now, loc)
	units, hasUnits := period.Units(now, loc, set.Schedule, worked, nil)
	if hasUnits {
		snap.Units = &units
	}
	// The weighted units N', E', R', U', H' (D-3.37); with no offer they are the
	// real ones, bit-identical (I-13).
	weighted := units
	if weight != nil {
		if wu, ok := period.Units(now, loc, set.Schedule, worked, weight); ok {
			weighted = wu
		}
	}
	if hasUnits {
		snap.Efficiency, snap.HasEfficiency = pace.Efficiency(x, weighted.Total, weighted.Elapsed)
		snap.PacePercent, snap.HasPacePercent = pace.PercentOfIdeal(x, weighted.Total, weighted.Elapsed)
	}
	if resetAhead {
		snap.UnitsToReset, snap.HasUnitsToReset = unitsToReset(period, units, hasUnits, now, loc, set.Schedule, worked)
	}
	if hasUnits && resetAhead {
		dayBased(&snap, state, units, weighted, period, set, now, worked, timeline, f0, weight)
	}
	snap.Judgement = outlook.Judge(outlook.VerdictInput{Used: x, Redistribution: snap.Redistribution, Summary: snap.Summary})

	upcoming := 2
	if set.ChartDays == 30 {
		upcoming = 5
	}
	snap.Chart = advice.Chart(advice.ChartInput{
		Points: state.DailyUsage, Schedule: set.Schedule, Kind: period.Kind, Start: period.Start, End: period.End,
		TotalUnits: weighted.Total, Now: now, Location: loc, PastDays: set.ChartDays, UpcomingDays: upcoming,
		Weight:      weight,
		TodayBudget: snap.TodayBudget, HasTodayBudget: snap.HasTodayBudget,
		PerUnit: perUnit(snap.Redistribution), HasPerUnit: snap.Redistribution != nil,
	})
	snap.Stats = advice.Summarize(snap.Chart, now, loc)
	if hasUnits {
		// The rated days can precede the period: an offer that ended before it
		// still weighs them, though the window itself takes the plain path.
		ratedFrom := quotaperiod.AddDays(today, -set.ChartDays, loc)
		if spanStart.Before(ratedFrom) {
			ratedFrom = spanStart
		}
		rated := timeline.Weight(ratedFrom, period.End, f0)
		if rating, ok := advice.Rate(state.DailyUsage, set.Schedule, weighted.Total, now, loc, set.ChartDays, rated); ok {
			snap.Rating = &rating
		}
	}
	if set.LocalTokens != nil {
		localInsights(&snap, state, set, f0)
	}
	snap.Tip = tip(snap, set.TipDraw)
	return snap, state, true
}

// withoutUtilization fills what does not depend on the used quota: the days
// and working units to the reset and the chart over the history already kept
// (E14). The percentage metrics stay undefined and nothing is recorded.
func withoutUtilization(snap *WindowSnapshot, in Input, w Window) {
	set, loc, now := in.Settings, in.Settings.Location, in.Now
	period, err := quotaperiod.ResolvePeriod(
		quotaperiod.Window{Kind: w.Kind, Length: w.Length, ResetsAt: w.ResetsAt},
		in.Response.SubscriptionRenewsAt, set.Renewal, now, loc)
	if err != nil {
		period = quotaperiod.Period{Kind: w.Kind}
	}
	snap.Period = period
	if w.Kind == quotaperiod.RollingHours {
		return // read in hours, which needs the used quota
	}
	state := in.History[w.ID]
	resetAhead := !period.End.IsZero() && period.End.After(now)
	// No baseline without a utilization, as in TypeScript: only samples stored
	// before the window lost its total can still mark today's work (D-2.4).
	var worked *float64
	if span, ok := pace.TodayActivity(state.RecentSamples, nil, set.FirstSession, now, loc); ok {
		hours := span.Hours()
		worked = &hours
	}
	set.Schedule = withDaysOffWorked(set.Schedule, state.DailyUsage, period, worked, now, loc)
	units, hasUnits := period.Units(now, loc, set.Schedule, worked, nil)
	var totalUnits float64
	if hasUnits {
		snap.Units, totalUnits = &units, units.Total
	}
	if resetAhead {
		snap.DaysToReset, snap.HasDaysToReset = period.DaysUntilReset(now, loc)
		snap.UnitsToReset, snap.HasUnitsToReset = unitsToReset(period, units, hasUnits, now, loc, set.Schedule, worked)
	}
	upcoming := 2
	if set.ChartDays == 30 {
		upcoming = 5
	}
	snap.Chart = advice.Chart(advice.ChartInput{
		Points: state.DailyUsage, Schedule: set.Schedule, Kind: period.Kind, Start: period.Start, End: period.End,
		TotalUnits: totalUnits, Now: now, Location: loc, PastDays: set.ChartDays, UpcomingDays: upcoming,
	})
	snap.Stats = advice.Summarize(snap.Chart, now, loc)
}

// dayOffActivity is the rise, in percentage points, above which a past day off
// counts as worked: the same threshold as the activity span (D-3.3).
const dayOffActivity = 0.05

// withDaysOffWorked gives a day off on which the quota was used the weight of
// what was worked (D-2.8): a past day of the period whose delta shows activity
// counts the 2 h floor, since only today's samples are kept to measure a span;
// today counts the hours worked so far. Days before the period start and days
// without activity stay 0. A disabled schedule has no days off.
func withDaysOffWorked(schedule quotaperiod.Schedule, points []history.DailyPoint, period quotaperiod.Period,
	worked *float64, now time.Time, loc *time.Location,
) quotaperiod.Schedule {
	if !schedule.Enabled || period.Start.IsZero() {
		return schedule
	}
	today := quotaperiod.DayStart(now, loc)
	first := quotaperiod.DayStart(period.Start, loc)
	hours := map[string]float64{}
	for _, point := range points {
		day := quotaperiod.DayStart(point.Day, loc)
		if !day.Before(today) || day.Before(first) || schedule.Days[day.Weekday()] > 0 {
			continue
		}
		if point.Used-point.Baseline() > dayOffActivity {
			hours[quotaperiod.DayKey(day, loc)] = 0
		}
	}
	if worked != nil && schedule.Days[today.Weekday()] == 0 {
		hours[quotaperiod.DayKey(today, loc)] = *worked
	}
	if len(hours) > 0 {
		schedule.Worked = hours
	}
	return schedule
}

// unitsToReset is R: the units' own remaining part with a known period start,
// else from the reset and the schedule alone (E9). The caller checks that the
// reset is still ahead.
func unitsToReset(period quotaperiod.Period, units quotaperiod.WorkingUnits, hasUnits bool,
	now time.Time, loc *time.Location, schedule quotaperiod.Schedule, worked *float64,
) (float64, bool) {
	if hasUnits {
		return units.Remaining, true
	}
	return period.UnitsToReset(now, loc, schedule, worked)
}

// localInsights crosses the window's daily work with the local tokens
// (§3.15): with offers the days are compared with work(d)/f0 in place of the
// delta (D-3.39), over the last ChartDays+1 daily points as Electron's
// analysis window: an older day would meet a partial token count. Rolling-hours
// windows never get here: a "daily" delta there spans several resets and
// measures nothing.
func localInsights(snap *WindowSnapshot, state history.State, set Settings, f0 float64) {
	points := slices.SortedStableFunc(slices.Values(state.DailyUsage), func(a, b history.DailyPoint) int { return a.Day.Compare(b.Day) })
	span := set.ChartDays
	if span <= 0 {
		span = 7 // the service's default chart
	}
	if keep := span + 1; len(points) > keep {
		points = points[len(points)-keep:]
	}
	deltas := make([]insights.Delta, 0, len(points))
	for _, point := range points {
		work, ok := point.WorkAt(f0)
		deltas = append(deltas, insights.Delta{Date: point.Day.In(set.Location).Format(time.DateOnly), Delta: work, Known: ok})
	}
	if y, ok := insights.TokenYield(set.LocalTokens, deltas); ok {
		snap.Yield = &y
	}
	if c, ok := insights.ConsumptionCause(set.LocalTokens, deltas); ok {
		snap.Cause = &c
	}
}

// rollingHours fills the reading in hours of a rolling-hours window (§3.9,
// with offers D-3.39): the hours are weighted by the timeline's w.
func rollingHours(snap *WindowSnapshot, period quotaperiod.Period, length int, now time.Time,
	timeline quotaperiod.Timeline, f0 float64, weight quotaperiod.WeightFunc,
) {
	hoursLeft, _ := period.HoursUntilReset(now)
	resetAhead := !period.End.IsZero() && period.End.After(now)
	// The weighted hours of the window need both bounds; without them the
	// window has no pacing and the real hours (zero) decide.
	weightedLeft := hoursLeft
	whWindow, whGone := float64(length), float64(length)
	if resetAhead && !period.Start.IsZero() {
		weightedLeft = timeline.WeightedHours(now, period.End, f0)
		whWindow = timeline.WeightedHours(period.Start, period.End, f0)
		whGone = timeline.WeightedHours(period.Start, now, f0)
	}
	v := 0.0
	if snap.HasInstantPace {
		v = snap.InstantPace
	}
	var autonomyHours float64
	switch {
	case snap.Used >= 100:
		autonomyHours = 0
	case v > 0 && resetAhead:
		autonomyHours = timeline.HoursUntilWeighted(now, period.End, f0, (100-snap.Used)/v)
	}
	hourly, ok := outlook.HourlyOutlook(snap.Used, snap.InstantPace, snap.HasInstantPace, period.End, !period.End.IsZero(), now, weightedLeft, autonomyHours)
	if ok {
		snap.Hourly = &hourly
		over, isOver := outlook.OveruseOf(snap.Used, hourly.ProjectedAtReset, !hourly.ResetPassed)
		if isOver && hourly.HasAutonomy {
			snap.Overuse = &over
			snap.RunsOutAt = now.Add(time.Duration(hourly.AutonomyHours * float64(time.Hour)))
		}
	}
	snap.Ceiling, snap.HasCeiling = pace.Ceiling(snap.Remaining, 0, weightedLeft)
	if resetAhead {
		if weight == nil {
			snap.IdealUsed, snap.HasIdealUsed = pace.RollingIdealUsed(hoursLeft, length)
		} else {
			snap.IdealUsed, snap.HasIdealUsed = pace.RollingIdealUsedWeighted(whGone, whWindow)
		}
	}
	var ideal float64
	var hasIdeal bool
	if weight == nil {
		ideal, hasIdeal = pace.RollingIdealHourly(length)
	} else if resetAhead && !period.Start.IsZero() {
		ideal, hasIdeal = pace.RollingIdealHourlyWeighted(whWindow)
	}
	gauge(snap, ideal, hasIdeal)
}

// dayBased fills the readings of a day-based window with known bounds and a
// reset still ahead (§3.2 to §3.8, §3.13; with offers D-3.37 to D-3.39).
// units are the real ones (preliminary, under-use quarters, run-out day), weighted
// the N', E', R', U', H' the formulas use.
func dayBased(snap *WindowSnapshot, state history.State, units, weighted quotaperiod.WorkingUnits,
	period quotaperiod.Period, set Settings, now time.Time, worked *float64,
	timeline quotaperiod.Timeline, f0 float64, weight quotaperiod.WeightFunc,
) {
	loc := set.Location
	recent, hasRecent := pace.RecentPace(state.DailyUsage, set.Schedule, period, now, loc, f0)
	work := periodWork(snap.Used, state.DailyUsage, period, timeline, f0, now, loc)
	p, hasPace := pace.Blend(work, units.Elapsed, recent, hasRecent)
	autonomy, hasAutonomy := autonomyOf(snap.Used, p, hasPace, period, now, loc, set.Schedule, worked, timeline, f0, weight)
	summary := outlook.Summarize(outlook.SummaryInput{
		Used: snap.Used, PeriodWork: work, ElapsedUnits: units.Elapsed,
		RemainingUnits: weighted.Remaining, UnitsToReset: units.Remaining,
		RecentPace: recent, HasRecent: hasRecent, Autonomy: autonomy, HasAutonomy: hasAutonomy,
	})
	snap.Summary = &summary
	if !summary.Preliminary {
		if over, ok := outlook.OveruseOf(snap.Used, summary.Projection, true); ok {
			if day, ok := period.RunOutDay(now, loc, set.Schedule, worked, summary.Autonomy); ok && summary.HasAutonomy {
				snap.Overuse, snap.RunsOutAt = &over, day
			}
		}
		if under, ok := outlook.UnderuseOf(snap.Used, summary.Projection, units.Elapsed, units.Total); ok {
			snap.Underuse = &under
		}
	}
	if r, ok := outlook.Redistribute(snap.Remaining, weighted.FromToday, weighted.Total, units.FromToday); ok {
		snap.Redistribution = &r
	}
	inPeriod := !now.Before(period.Start)
	// u(today): on a rolling-days window only today's part inside it, like U
	// (D-3.15, #329); with offers u'(today), the mean over the whole of today
	// (D-3.37), so today's budget stays fixed when a known offer ends during
	// the day (OF-3).
	dayUnit := period.DayUnitInside(now, loc, set.Schedule, weight)
	snap.TodayBudget, snap.HasTodayBudget = outlook.TodayBudget(snap.Baseline, snap.HasBaseline && inPeriod,
		weighted.FromToday, dayUnit)
	snap.PaceAlert = snap.HasTodayBudget && outlook.PaceAlert(snap.UsedToday, snap.TodayBudget)

	hoursLeft, _ := period.HoursUntilReset(now)
	snap.Ceiling, snap.HasCeiling = pace.Ceiling(snap.Remaining, weighted.RemainingHours, hoursLeft)
	snap.IdealUsed, snap.HasIdealUsed = pace.IdealUsed(weighted.Elapsed, weighted.Total)
	share, _ := pace.EvenShare(weighted.Total)
	ideal, hasIdeal := pace.IdealHourly(share, set.Schedule.HoursPerDay)
	gauge(snap, ideal, hasIdeal)
}

// autonomyOf returns a, the real working units until x reaches 100 at pace p
// (D-3.10): with offers the weighted walk from now, past the reset with the
// last weight (D-3.39); without them the plain (100 - x) / p, bit-identical (I-13).
func autonomyOf(used, p float64, hasPace bool, period quotaperiod.Period, now time.Time, loc *time.Location,
	schedule quotaperiod.Schedule, worked *float64, timeline quotaperiod.Timeline, f0 float64, weight quotaperiod.WeightFunc,
) (float64, bool) {
	if weight == nil {
		a := pace.Autonomy(used, p, hasPace)
		return a, !math.IsInf(a, 0)
	}
	switch {
	case used >= 100:
		return 0, true
	case !hasPace || p <= 0:
		return math.Inf(1), false
	default:
		return period.AutonomyUnits(now, loc, schedule, worked, timeline, f0, (100-used)/p), true
	}
}

// periodWork returns X', the work done in the period in today's percentage
// points (D-3.38): x plus, over the period's daily points, work(d)/f0 minus
// the point's raw delta, plus the unaccounted part of x times (f(period
// start)/f0 - 1). The points are walked by day and both sums restart at a
// point whose baseline is 0 — a reset inside the window (D-3.35, B-15) or the
// first day of a rolling-days window: the points before it belong to the old
// window and x holds only what was consumed since the reset. Without offers
// every term is 0 and X' = x, bit-identical (I-13).
func periodWork(x float64, points []history.DailyPoint, period quotaperiod.Period, timeline quotaperiod.Timeline, f0 float64, now time.Time, loc *time.Location) float64 {
	if period.Start.IsZero() {
		return x
	}
	first := quotaperiod.DayStart(period.Start, loc)
	today := quotaperiod.DayStart(now, loc)
	sorted := slices.SortedStableFunc(slices.Values(points), func(a, b history.DailyPoint) int { return a.Day.Compare(b.Day) })
	var sumTerm, sumRaw float64
	for _, point := range sorted {
		day := quotaperiod.DayStart(point.Day, loc)
		if day.Before(first) || day.After(today) {
			continue
		}
		if point.Baseline() == 0 {
			sumTerm, sumRaw = 0, 0 // the count starts over at the reset
		}
		raw := point.RawDelta()
		work := raw
		if point.Work != nil {
			work = *point.Work
		}
		sumTerm += work/f0 - raw
		sumRaw += raw
	}
	unaccounted := max(0, x-sumRaw)
	startFactor := timeline.FactorAt(period.Start)
	return max(0, x+sumTerm+unaccounted*(startFactor/f0-1))
}

// windowTimeline builds the offer timeline of the window at now (D-3.36): the
// recorded entries at or before now plus the change points recomputed from
// the offers in hand after now, and f0 = f(now).
func windowTimeline(in Input, w Window, state history.State, now time.Time) (quotaperiod.Timeline, float64) {
	f0 := usage.FactorAt(in.Response.Offers, in.ManualOffers, w.ID, now)
	future := usage.FutureChanges(in.Response.Offers, in.ManualOffers, w.ID, now)
	// f0 is held from now on: on a stale read, or after a manual offer added
	// between two reads, the recorded past may say another factor at now.
	return quotaperiod.NewTimeline(state.FactorChanges, now, future, f0), f0
}

func gauge(snap *WindowSnapshot, ideal float64, hasIdeal bool) {
	snap.Target, snap.HasTarget = pace.Target(snap.Ceiling, snap.HasCeiling, ideal, hasIdeal)
	if snap.HasTarget {
		v := 0.0
		if snap.HasInstantPace {
			v = snap.InstantPace
		}
		snap.Gauge, snap.HasGauge = pace.GaugePosition(v, snap.Target), true
	}
}

func tip(snap WindowSnapshot, draw float64) *advice.Tip {
	in := advice.TipInput{Used: snap.Used, DaysToReset: snap.DaysToReset, HasDaysToReset: snap.HasDaysToReset}
	if s := snap.Summary; s != nil {
		in.Preliminary, in.Autonomy, in.HasAutonomy, in.WorkingUnitsToReset = s.Preliminary, s.Autonomy, s.HasAutonomy, s.WorkingUnitsToReset
		in.Projection, in.HasProjection = s.Projection, s.HasPace
	}
	if c := snap.Cause; c != nil {
		in.Cause = &advice.Cause{HighPercent: float64(c.HighDaysHighContextPercent), LowPercent: float64(c.LowDaysHighContextPercent), Days: c.DaysCompared}
	}
	picked, ok := advice.PickTip(advice.TipCandidates(in), draw)
	if !ok {
		return nil
	}
	return &picked
}

func perUnit(r *outlook.Redistribution) float64 {
	if r == nil {
		return 0
	}
	return r.PerUnit
}

// record applies the read to the window's history through history.Record,
// as the refresh loop does (internal/refresh): the read's own moment decides
// its day, its period and the previous day, not the moment the snapshot is
// built (a read just before midnight belongs to the day and the period it was
// taken in). A stale read is ignored by history.Record (D4).
func record(in Input, w Window, x float64) history.State {
	stored, at := in.History[w.ID], in.Response.FetchedAt
	if !in.Response.Fresh {
		return stored
	}
	period, err := quotaperiod.ResolvePeriod(
		quotaperiod.Window{Kind: w.Kind, Length: w.Length, ResetsAt: w.ResetsAt},
		in.Response.SubscriptionRenewsAt, in.Settings.Renewal, at, in.Settings.Location)
	if err != nil {
		period = quotaperiod.Period{Kind: w.Kind}
	}
	factor := usage.FactorAt(in.Response.Offers, in.ManualOffers, w.ID, at)
	future := usage.FutureChanges(in.Response.Offers, in.ManualOffers, w.ID, at)
	return history.Record(stored, history.Sample{At: at, Used: x, Fresh: true, Factor: factor, Future: future}, at, recordSettings(stored, period, in.Settings, at))
}

// recordSettings gives history.Record the calendar, the retention and the
// window's period at the read's moment.
func recordSettings(state history.State, period quotaperiod.Period, set Settings, at time.Time) history.Settings {
	retention := set.RetentionDays
	if retention <= 0 {
		retention = defaultRetentionDays
	}
	return history.NewSettings(set.Location, retention, period.Start, state.DailyUsage, at)
}

// verdictRank orders the verdicts the widget opens on first.
var verdictRank = map[outlook.Verdict]int{outlook.Exhausted: 2, outlook.AtRisk: 1}

// Critical returns the index of the window the widget opens on: an exhausted
// or at-risk window first, then the most used, then one with pacing (§3.10).
// A window without a utilization ranks below every window with one (E14).
// It is -1 without windows.
func Critical(windows []WindowSnapshot) int {
	if len(windows) == 0 {
		return -1
	}
	order := make([]int, len(windows))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		wa, wb := windows[a], windows[b]
		return cmp.Or(
			cmp.Compare(verdictRank[wb.Judgement.Verdict], verdictRank[wa.Judgement.Verdict]),
			compareUsed(wb, wa),
			cmp.Compare(boolRank(paced(wb)), boolRank(paced(wa))),
		)
	})
	return order[0]
}

func compareUsed(a, b WindowSnapshot) int {
	if a.HasUsed != b.HasUsed {
		return cmp.Compare(boolRank(a.HasUsed), boolRank(b.HasUsed))
	}
	return cmp.Compare(a.Used, b.Used)
}

func paced(w WindowSnapshot) bool {
	return w.Units != nil || w.Hourly != nil
}

func boolRank(b bool) int {
	if b {
		return 1
	}
	return 0
}
