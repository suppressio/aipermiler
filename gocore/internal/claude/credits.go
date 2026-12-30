package claude

import (
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/usage"
)

// creditsEndpoint names the /usage panel block in a drift report (#257).
const creditsEndpoint = "claude /usage panel (Usage credits)"

// markerCredits starts the "Usage credits" block of the /usage panel.
const markerCredits = "usagecredits"

// creditsBlock matches the block on normalized panel text (no white space, lower
// case), e.g. `usagecredits█████9%used$14.74/$150.00spent·resetsdec1(europe/rome)`
// (Windows 11, 2.1.319, #249; values replaced in docs and tests), or with the year,
// seen once the reset fell in a year other than the current one:
// `…░░░5%used$0.50/$10.00spent·resetsjan1,2027(europe/rome)` (Windows 11, 2.1.333, 1 December 2026, #394).
// The symbol before each amount is kept so a currency other than $ is told apart from
// a garbled block.
var creditsBlock = regexp.MustCompile(`usagecredits[^%]*?\d+(?:\.\d+)?%used([^\d/]+)(\d[\d,]*(?:\.\d+)?)/([^\d/]+)(\d[\d,]*(?:\.\d+)?)spent[^a-z]*resets([a-z]{3})(\d{1,2})(?:,(\d{4}))?\(`)

var months = map[string]time.Month{
	"jan": time.January, "feb": time.February, "mar": time.March, "apr": time.April,
	"may": time.May, "jun": time.June, "jul": time.July, "aug": time.August,
	"sep": time.September, "oct": time.October, "nov": time.November, "dec": time.December,
}

// mapCredits reads the "Usage credits" block of a plan billed through usage credits
// (#255) as the monthly `spend` window of v0.4.x: no block, or a currency other than
// $, keeps the usage_credits notice; a block that does not read is format drift.
// On drift the normalized panel is logged at debug level, redacted to what the
// panel itself shows (#493): the evidence to decide the real fix if it recurs.
func mapCredits(panel string, now time.Time, logger *slog.Logger) (usage.Usage, error) {
	notice := unavailableBecause(ReasonUsageCredits, "Claude Code is signed in on a plan billed through usage credits, which has no quota windows")
	if !strings.Contains(panel, markerCredits) {
		return usage.Usage{}, notice
	}
	// Only the last redraw of the block counts: an earlier complete one must not hide
	// a last one that does not read.
	m := creditsBlock.FindStringSubmatch(panel[strings.LastIndex(panel, markerCredits):])
	if m == nil {
		logCreditsDrift(logger, panel)
		return usage.Usage{}, creditsDrift()
	}
	if m[1] != "$" || m[3] != "$" {
		return usage.Usage{}, notice
	}
	used, okUsed := amount(m[2])
	limit, okLimit := amount(m[4])
	month, okMonth := months[m[5]]
	day, err := strconv.Atoi(m[6])
	if !okUsed || !okLimit || limit <= 0 || !okMonth || err != nil {
		logCreditsDrift(logger, panel)
		return usage.Usage{}, creditsDrift()
	}
	year := 0 // 0: the panel gave no year
	if m[7] != "" {
		// Four ASCII digits, so Atoi cannot fail; 0000 is no year.
		if year, err = strconv.Atoi(m[7]); err != nil || year == 0 {
			logCreditsDrift(logger, panel)
			return usage.Usage{}, creditsDrift()
		}
	}
	reset, ok := nextReset(year, month, day, now)
	if !ok {
		logCreditsDrift(logger, panel)
		return usage.Usage{}, creditsDrift()
	}
	length := 1.0
	return usage.Usage{QuotaWindows: []usage.QuotaWindow{{
		ID: "spend", Label: "Spend limit", PeriodType: usage.PeriodBillingCycle, PeriodLength: &length,
		Unit: usage.UnitCount, Used: used, Total: &limit, ResetsAt: &reset,
	}}}, nil
}

// logCreditsDrift logs, at debug level, the credits block that did not read and
// the state of the capture (#493): which markers the panel had and the settle
// time it was captured after, to tell a block captured too early from one drawn
// in another order. The normalized panel holds only what /usage shows the user.
func logCreditsDrift(logger *slog.Logger, panel string) {
	if logger == nil {
		return
	}
	logger.Debug("Claude usage credits block not recognized",
		"panel", panel[strings.LastIndex(panel, markerCredits):], // mapCredits found the marker
		"settle", defaultTiming.panelSettle,
		"percentUsed", strings.Contains(panel, markerPanel),
		"usageTab", strings.Contains(panel, markerUsageTab),
		"refreshing", strings.Contains(panel, markerRefreshing))
}

// amount reads `1,234.56`.
func amount(s string) (float64, bool) {
	v, err := strconv.ParseFloat(strings.ReplaceAll(s, ",", ""), 64)
	return v, err == nil && v >= 0
}

// nextReset is the reset of month/day at local midnight: the panel gives no time, and
// the zone it shows is this machine's (inferred). Without a year it is the next
// occurrence after now; with one (seen once the reset fell in a year other than the
// current one, #394) the date as written, also when it already passed: a panel that could
// not refresh shows the cycle that ended. A date that exists in no year (apr 31) is
// false; feb 29 without a year waits for a leap year.
func nextReset(year int, month time.Month, day int, now time.Time) (time.Time, bool) {
	if year != 0 {
		reset := time.Date(year, month, day, 0, 0, 0, 0, time.Local)
		if reset.Year() == year && reset.Month() == month && reset.Day() == day {
			return reset.UTC(), true
		}
		return time.Time{}, false
	}
	current := now.In(time.Local).Year()
	for y := current; y <= current+8; y++ {
		reset := time.Date(y, month, day, 0, 0, 0, 0, time.Local)
		if reset.Month() == month && reset.Day() == day && reset.After(now) {
			return reset.UTC(), true
		}
	}
	return time.Time{}, false
}

func creditsDrift() *usage.Error {
	return &usage.Error{Code: usage.CodeFormatDrift, Message: "Claude: the Usage credits block of /usage was not recognized", Endpoint: creditsEndpoint}
}
