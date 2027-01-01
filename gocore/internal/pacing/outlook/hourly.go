package outlook

import "time"

// Hourly is the outlook of a rolling-hours window, read in hours (§3.9).
type Hourly struct {
	// HoursLeft is max(0, resetsAt - now).
	HoursLeft float64
	// ProjectedAtReset is x + v * HoursLeft in pp, not capped.
	ProjectedAtReset float64
	// AutonomyHours is the hours the quota lasts at the instant pace; only
	// meaningful when HasAutonomy.
	AutonomyHours float64
	HasAutonomy   bool
	// ResetPassed is true when resetsAt <= now (stale data, E5): the window
	// has no forward-looking verdict.
	ResetPassed bool
}

// HourlyOutlook returns the outlook of a rolling-hours window (D-3.20). No
// measured instant pace counts as 0 for the projection. Autonomy is 0 when
// x >= 100, (100 - x) / v when v > 0, otherwise absent. With the reset passed
// the hours left are 0, the projection is x and there is no autonomy
// whatever x and v. It is false without a reset moment (hasReset false).
//
// weightedHoursLeft and autonomyHours are the offer-aware values (#546, D-3.39):
// the integral of w over the hours left and the real hours until 100 walking the
// weights. With a constant factor they are the plain hoursLeft and (100-x)/v.
func HourlyOutlook(used, instantPace float64, hasPace bool, resetsAt time.Time, hasReset bool, now time.Time, weightedHoursLeft, autonomyHours float64) (Hourly, bool) {
	if !hasReset {
		return Hourly{}, false
	}
	if !resetsAt.After(now) {
		return Hourly{ProjectedAtReset: used, ResetPassed: true}, true
	}
	v := 0.0
	if hasPace {
		v = instantPace
	}
	hoursLeft := resetsAt.Sub(now).Hours()
	// float64() rounds the product: no fused multiply-add, same digits on
	// every architecture (HYP#368).
	out := Hourly{HoursLeft: hoursLeft, ProjectedAtReset: used + float64(v*weightedHoursLeft)}
	switch {
	case used >= 100:
		out.HasAutonomy = true
	case v > 0:
		out.AutonomyHours, out.HasAutonomy = autonomyHours, true
	}
	return out, true
}
