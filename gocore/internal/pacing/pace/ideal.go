package pace

// EvenShare returns s = 100 / N in percentage points per working unit (D-3.4),
// and false when N <= 0: there is no pacing.
func EvenShare(totalUnits float64) (float64, bool) {
	if totalUnits <= 0 {
		return 0, false
	}
	return 100 / totalUnits, true
}

// IdealHourly returns s_h = s / hoursPerDay in pp/h for a day-based window
// (D-3.5), and false without a positive share or working day length.
func IdealHourly(share, hoursPerDay float64) (float64, bool) {
	if share <= 0 || hoursPerDay <= 0 {
		return 0, false
	}
	return share / hoursPerDay, true
}

// RollingIdealHourly returns 100 / periodLength in pp/h for a rolling-hours
// window (D-3.5: a 5 h window is 20 pp/h), and false when the length is unknown.
func RollingIdealHourly(periodLengthHours int) (float64, bool) {
	if periodLengthHours <= 0 {
		return 0, false
	}
	return 100 / float64(periodLengthHours), true
}

// negligibleUtilization is the used percentage below which a ratio on almost
// nothing is noise (D-3.6).
const negligibleUtilization = 0.1

// Efficiency returns idx = s / (x / E) (D-3.6): the ideal pace over the actual
// period-average pace, cumulative since the period start. It is false when
// x < 0.1, N <= 0 or E <= 0. It does not apply to rolling hours: the caller
// does not ask for it.
func Efficiency(used, totalUnits, elapsedUnits float64) (float64, bool) {
	share, ok := EvenShare(totalUnits)
	if !ok || elapsedUnits <= 0 || used < negligibleUtilization {
		return 0, false
	}
	return share / (used / elapsedUnits), true
}

// IdealUsed returns x* = 100 × E / N in pp (D-3.29): where the used quota of a
// day-based window would be now at the even share. It is capped at 100 and
// false when N <= 0.
func IdealUsed(elapsedUnits, totalUnits float64) (float64, bool) {
	if totalUnits <= 0 {
		return 0, false
	}
	return min(100, max(0, 100*elapsedUnits/totalUnits)), true
}

// RollingIdealUsed returns x* = 100 × (1 − hoursLeft / periodLength) in pp for
// a rolling-hours window (D-3.29), within [0, 100], and false when the length
// is unknown.
func RollingIdealUsed(hoursLeft float64, periodLengthHours int) (float64, bool) {
	if periodLengthHours <= 0 {
		return 0, false
	}
	return min(100, max(0, 100*(1-hoursLeft/float64(periodLengthHours)))), true
}

// RollingIdealUsedWeighted returns x* = 100 × weightedHoursGone / weightedHours
// of the window for a rolling-hours window with offers (#546, D-3.39), within
// [0, 100]. With a constant factor the weighted hours are the real ones.
func RollingIdealUsedWeighted(weightedHoursGone, weightedHoursWindow float64) (float64, bool) {
	if weightedHoursWindow <= 0 {
		return 0, false
	}
	return min(100, max(0, 100*weightedHoursGone/weightedHoursWindow)), true
}

// RollingIdealHourlyWeighted returns s_h = 100 / weightedHours of the window
// in pp/h for a rolling-hours window with offers (#546, D-3.39), and false when
// the weighted length is not positive.
func RollingIdealHourlyWeighted(weightedHoursWindow float64) (float64, bool) {
	if weightedHoursWindow <= 0 {
		return 0, false
	}
	return 100 / weightedHoursWindow, true
}

// PercentOfIdeal returns π = 100 × (x / E) / s = 100 / idx (D-3.30): the actual
// period-average pace as a share of the ideal one, 100 on it, over 100 faster.
// It is false where the efficiency is (HYP#67).
func PercentOfIdeal(used, totalUnits, elapsedUnits float64) (float64, bool) {
	idx, ok := Efficiency(used, totalUnits, elapsedUnits)
	if !ok || idx <= 0 {
		return 0, false
	}
	return 100 / idx, true
}
