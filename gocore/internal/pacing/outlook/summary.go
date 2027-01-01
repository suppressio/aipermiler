package outlook

import (
	"github.com/suppressio/aipermiler/gocore/internal/pacing/pace"
)

// preliminaryBelow is the elapsed working units under which projection and
// autonomy are flagged preliminary (§3.13).
const preliminaryBelow = 2

// Preliminary reports whether the elapsed working units E are too few for the
// projection to be trusted (§3.13): below 2 the warning colour and the pace
// override of the verdict are off.
func Preliminary(elapsedUnits float64) bool {
	return elapsedUnits < preliminaryBelow
}

// Summary is the projection and autonomy of a day-based window (§3.13).
type Summary struct {
	// Pace is the blended pace p; only meaningful when HasPace.
	Pace    float64
	HasPace bool
	// Projection is x + p * R in pp, not capped at 100 (with offers R', D-3.39).
	Projection float64
	// Autonomy is in working units, finite; HasAutonomy is false when it is
	// unknown or the window is not consuming (no +Inf: the value goes into JSON).
	Autonomy    float64
	HasAutonomy bool
	// WorkingUnitsToReset is R.
	WorkingUnitsToReset float64
	Preliminary         bool
}

// SummaryInput gathers what the summary reads.
type SummaryInput struct {
	// Used is x, not clamped.
	Used float64
	// PeriodWork is X', the work done in the period in today's percentage
	// points (#546, D-3.38); it is x without offers.
	PeriodWork float64
	// ElapsedUnits is E, the real one: preliminary and the blend's denominator.
	ElapsedUnits float64
	// RemainingUnits is R', the weighted one, for the projection (D-3.39);
	// without offers it is R.
	RemainingUnits float64
	// UnitsToReset is R, the real one the autonomy is compared with.
	UnitsToReset float64
	// RecentPace is p_r; HasRecent is false without one.
	RecentPace float64
	HasRecent  bool
	// Autonomy is a from the weighted walk (D-3.39); HasAutonomy is false when
	// it is unknown or infinite. The caller computes it, the walk needs the
	// period, which this package does not import.
	Autonomy    float64
	HasAutonomy bool
}

// Summarize builds the projection summary from the used quota, the period's
// work, the elapsed and remaining working units and the recent pace (D-3.8 to
// D-3.10, §3.13; with offers D-3.38/D-3.39).
func Summarize(in SummaryInput) Summary {
	p, ok := pace.Blend(in.PeriodWork, in.ElapsedUnits, in.RecentPace, in.HasRecent)
	autonomy := in.Autonomy
	hasAutonomy := in.HasAutonomy
	if !hasAutonomy {
		autonomy = 0
	}
	return Summary{
		Pace:                p,
		HasPace:             ok,
		Projection:          pace.Projection(in.Used, p, ok, in.RemainingUnits),
		Autonomy:            autonomy,
		HasAutonomy:         hasAutonomy,
		WorkingUnitsToReset: in.UnitsToReset,
		Preliminary:         Preliminary(in.ElapsedUnits),
	}
}
