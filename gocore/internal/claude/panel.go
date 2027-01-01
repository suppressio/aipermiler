package claude

import (
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/suppressio/aipermiler/gocore/internal/usage"

	// The panel names zones by IANA name or US abbreviation; Windows ships no
	// zone database, so the core carries its own (#547).
	_ "time/tzdata"
)

// The /usage panel beyond the two known windows (#547): the factor note on a
// window's title, the promotion line with the offer's end, and any other
// window-shaped block. The parser knows the shape of the lines, not their
// names: no list of models or promotions.

// percentLine is a window's "N% used" line; a progress bar may precede the
// number, and a cursor move may have dropped every space (`12%used`).
var percentLine = regexp.MustCompile(`(?i)^[^0-9]*(\d+(?:\.\d+)?)\s*%\s*used\s*$`)

// resetsLine is a window's "Resets ..." line, indented like the panel draws it,
// same space caveat.
var resetsLine = regexp.MustCompile(`(?i)^\s*resets\s*(.+)$`)

// spentLine marks the "Usage credits" block (#255): its percent line is followed
// by the amounts line, so it is a credits block, not a window.
var spentLine = regexp.MustCompile(`(?i)\bspent\b`)

// factorNote is a note after a title's middle dot: "2x", "Up to 2x", "1.5x",
// with the multiplication sign too.
var factorNote = regexp.MustCompile(`(?i)^(up\s+to\s+)?(\d+(?:\.\d+)?)\s*[x×]$`)

// promoNote names the offer at the start of a promotion line, unanchored
// ("Up to 2x usage until ...").
var promoNote = regexp.MustCompile(`(?i)^\s*(up\s+to\s+)?(\d+(?:\.\d+)?)\s*[x×](?:[^\pL\d]|$)`)

// digitX marks a note that holds a digit followed by x or ×: it looks like a
// factor note, so when it does not read it is an unreadable offer, not an
// unknown note to ignore.
var digitX = regexp.MustCompile(`(?i)\d\s*[x×]`)

// untilLine finds a promotion's "until" and what follows it.
var untilLine = regexp.MustCompile(`(?i)\buntil\b\s*(.*)$`)

// dateStart says the text after "until" begins like a date (a month name or a
// digit): only then is the line a promotion line.
var dateStart = regexp.MustCompile(`(?i)^\s*((jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]*\s+)?\d`)

// panelDate reads the date and zone of a reset or promotion: "Jan 3, 4pm PT",
// "9:30pm (Europe/Rome)", "Jan 6, 2027 10:30pm", "4pm". With or without a year,
// with or without minutes, am/pm; the zone is an IANA name in parentheses or a
// token after the time.
var panelDate = regexp.MustCompile(`(?i)^(?:(jan|feb|mar|apr|may|jun|jul|aug|sep|oct|nov|dec)[a-z]*\.?\s+(\d{1,2})(?:\s*,?\s*(\d{4}))?\s*,?\s*)?(\d{1,2})(?::(\d{2}))?\s*([ap])\.?m\.?\s*([a-z0-9_/+-]*)?$`)

// zoneInParens takes the trailing "(Europe/Rome)" of a reset line.
var zoneInParens = regexp.MustCompile(`\(([^()]*)\)\s*$`)

// usZoneAbbrevs maps the US abbreviations the provider uses to IANA zones, so
// daylight saving is right; the plain ones (PT, MT, CT, ET) resolve through the
// zone the date falls in.
var usZoneAbbrevs = map[string]string{
	"PT": "America/Los_Angeles", "PST": "America/Los_Angeles", "PDT": "America/Los_Angeles",
	"MT": "America/Denver", "MST": "America/Denver", "MDT": "America/Denver",
	"CT": "America/Chicago", "CST": "America/Chicago", "CDT": "America/Chicago",
	"ET": "America/New_York", "EST": "America/New_York", "EDT": "America/New_York",
	"UTC": "UTC", "GMT": "UTC",
}

// maxFactor bounds a readable factor note.
const maxFactor = 100

// resetMatchTolerance is how far a panel reset may sit from the status line's
// resets_at to be the same window (the panel shows minute precision). It is
// only a fallback: the two known windows are matched by title first.
const resetMatchTolerance = 90 * time.Second

// knownTitles maps the normalized panel title of each of the core's own two
// windows to its id: "currentsession" -> claude-5h, "currentweek(allmodels)"
// -> claude-7d. These are the names of our own two windows, not a list of
// models or promotions; a block with one of these titles whose window the
// status line JSON did not give is skipped, never an extra window.
var knownTitles = map[string]string{
	"currentsession":         "claude-5h",
	"currentweek(allmodels)": "claude-7d",
}

// titleKey compares a panel title without spaces and case.
func titleKey(title string) string {
	return strings.Map(func(r rune) rune {
		if unicode.IsSpace(r) {
			return -1
		}
		return unicode.ToLower(r)
	}, title)
}

// panelBlock is one window-shaped block of the rendered panel.
type panelBlock struct {
	title    string   // the title as shown, without the notes
	notes    []string // the raw notes after the middle dots, if any
	percent  float64
	resetsAt *time.Time
	resetBad bool // the reset line looked like one but did not read
}

// panelPromo is a promotion line: the offer end it carries, and the factor it
// names when it names one.
type panelPromo struct {
	line    string
	hasNote bool
	factor  float64
	end     *time.Time
	bad     bool // looked like a promotion line but its end did not read
}

// parsePanel reads the rendered panel lines into window blocks and promotion
// lines. debug collects the parts that looked like an offer but did not read.
func parsePanel(lines []string, now time.Time) (blocks []panelBlock, promos []panelPromo, debug []string) {
	for i := 0; i < len(lines); {
		line := lines[i]
		if strings.TrimSpace(line) == "" || percentLine.MatchString(line) || resetsLine.MatchString(line) || spentLine.MatchString(line) {
			i++
			continue
		}
		if i+1 < len(lines) && percentLine.MatchString(lines[i+1]) {
			// A title line directly followed by a "N% used" line: a window
			// block, or the Usage credits block when an amounts line follows.
			title, notes := splitTitle(line)
			b := panelBlock{title: title, notes: notes, percent: percentOf(lines[i+1])}
			j := i + 2
			if j < len(lines) && spentLine.MatchString(lines[j]) {
				i = j + 1 // the credits block: percent + "$x / $y spent", not a window
				continue
			}
			if j < len(lines) {
				if m := resetsLine.FindStringSubmatch(lines[j]); m != nil {
					b.resetsAt, b.resetBad = parseReset(m[1], now)
					if b.resetBad {
						debug = append(debug, "reset line: "+lines[j])
					}
					j++
				}
			}
			blocks = append(blocks, b)
			i = j
			continue
		}
		i++
	}
	for i := range lines {
		if p, ok := parsePromo(lines, i, now); ok {
			if p.bad {
				debug = append(debug, "offer end line: "+p.line)
			}
			promos = append(promos, p)
		}
	}
	return blocks, promos, debug
}

// splitTitle splits a title line at the middle dots: the first part is the
// title, each following part is a note ("Current session · 2x · new").
func splitTitle(line string) (title string, notes []string) {
	parts := strings.Split(line, "·")
	title = strings.TrimSpace(parts[0])
	for _, part := range parts[1:] {
		if note := strings.TrimSpace(part); note != "" {
			notes = append(notes, note)
		}
	}
	return title, notes
}

// percentOf reads the number of a "N% used" line.
func percentOf(line string) float64 {
	m := percentLine.FindStringSubmatch(line)
	if m == nil {
		return 0
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil {
		return 0
	}
	return v
}

// parseReset reads the date part of a "Resets ..." line, cut at the middle dot.
func parseReset(rest string, now time.Time) (*time.Time, bool) {
	if i := strings.IndexRune(rest, '·'); i >= 0 {
		rest = rest[:i]
	}
	t, ok := parsePanelDate(strings.TrimSpace(rest), now)
	if !ok {
		return nil, true
	}
	return &t, false
}

// parsePromo reads lines[i] as a promotion line when it carries "until" and a
// date after it; a wrap over two lines is joined once. ok is false when the
// line is no promotion line at all.
func parsePromo(lines []string, i int, now time.Time) (panelPromo, bool) {
	line := lines[i]
	if resetsLine.MatchString(line) || percentLine.MatchString(line) {
		return panelPromo{}, false
	}
	m := untilLine.FindStringSubmatch(line)
	if m == nil || !dateStart.MatchString(m[1]) {
		return panelPromo{}, false
	}
	p := panelPromo{line: line}
	head := cutAtDot(line)
	u := untilLine.FindStringSubmatch(head)
	if u == nil {
		return panelPromo{}, false
	}
	before := head[:len(head)-len(u[0])]
	if n := promoNote.FindStringSubmatch(before); n != nil {
		if f, err := strconv.ParseFloat(n[2], 64); err == nil && f > 0 && f <= maxFactor {
			p.hasNote, p.factor = true, f
		}
	}
	end, ok := parsePanelDate(strings.TrimSpace(u[1]), now)
	if !ok && i+1 < len(lines) {
		// A wrap over two lines: join the next one once.
		joined := cutAtDot(line + " " + lines[i+1])
		if u2 := untilLine.FindStringSubmatch(joined); u2 != nil {
			end, ok = parsePanelDate(strings.TrimSpace(u2[1]), now)
		}
	}
	if !ok {
		p.bad = true
		return p, true
	}
	p.end = &end
	return p, true
}

// cutAtDot drops what follows the first middle dot ("· Terms apply: …").
func cutAtDot(s string) string {
	if i := strings.IndexRune(s, '·'); i >= 0 {
		return s[:i]
	}
	return s
}

// parsePanelDate reads one date with its zone and returns it as an instant.
// Without a year it takes the nearest occurrence that makes sense: the next one
// after now, but one that passed recently is a stale panel, not a farther one
// (less than an hour for a time only, less than a day for a month and day, the
// previous year included around the turn of the year). With a year the date as
// written, also when it already passed.
func parsePanelDate(expr string, now time.Time) (time.Time, bool) {
	expr = strings.TrimSpace(expr)
	zoneName := ""
	if m := zoneInParens.FindStringSubmatch(expr); m != nil {
		zoneName = m[1]
		expr = strings.TrimSpace(expr[:len(expr)-len(m[0])])
	}
	m := panelDate.FindStringSubmatch(expr)
	if m == nil {
		return time.Time{}, false
	}
	if zoneName == "" {
		zoneName = m[7]
	}
	loc, ok := panelZone(zoneName)
	if !ok {
		return time.Time{}, false
	}
	hour, err := strconv.Atoi(m[4])
	if err != nil || hour < 1 || hour > 12 {
		return time.Time{}, false
	}
	minute := 0
	if m[5] != "" {
		if minute, err = strconv.Atoi(m[5]); err != nil || minute > 59 {
			return time.Time{}, false
		}
	}
	h := hour % 12
	if m[6] == "p" || m[6] == "P" {
		h += 12
	}
	month := time.Month(0)
	day := 0
	if m[1] != "" {
		var okMonth bool
		month, okMonth = months[strings.ToLower(m[1][:3])]
		if !okMonth {
			return time.Time{}, false
		}
		if day, err = strconv.Atoi(m[2]); err != nil || day < 1 || day > 31 {
			return time.Time{}, false
		}
	}
	if m[3] != "" {
		year, err := strconv.Atoi(m[3])
		if err != nil || year < 1 || year > 9999 {
			return time.Time{}, false
		}
		t := time.Date(year, month, day, h, minute, 0, 0, loc)
		if t.Year() != year || t.Month() != month || t.Day() != day {
			return time.Time{}, false // apr 31 and the like exist in no year
		}
		return t, true
	}
	if month == 0 {
		// Time only ("12:10am"): the next occurrence after now — tonight's, not
		// this morning's — except one that passed less than an hour ago (a stale
		// panel), which stays in the past. time.Date normalizes the day change,
		// also on a day of 23 or 25 hours.
		n := now.In(loc)
		today := time.Date(n.Year(), n.Month(), n.Day(), h, minute, 0, 0, loc)
		if today.After(now) || now.Sub(today) < time.Hour {
			return today, true
		}
		return time.Date(n.Year(), n.Month(), n.Day()+1, h, minute, 0, 0, loc), true
	}
	// Month and day without a year: the next occurrence after now, except one
	// that passed less than a day ago (a stale panel) — which around the turn
	// of the year is last year's, not next year's.
	cur := now.In(loc).Year()
	var past, future *time.Time
	for y := cur - 1; y <= cur+1; y++ {
		cand := time.Date(y, month, day, h, minute, 0, 0, loc)
		if cand.Month() != month || cand.Day() != day {
			continue // feb 29 of a common year
		}
		if cand.After(now) {
			if future == nil || cand.Before(*future) {
				c := cand
				future = &c
			}
		} else if past == nil || cand.After(*past) {
			c := cand
			past = &c
		}
	}
	if past != nil && now.Sub(*past) < 24*time.Hour {
		return *past, true
	}
	if future != nil {
		return *future, true
	}
	if past != nil {
		return *past, true
	}
	return time.Time{}, false
}

// panelZone resolves a zone name: an IANA name (the panel's own parentheses), a
// US abbreviation the provider uses, or the machine's zone when none is given.
func panelZone(name string) (*time.Location, bool) {
	name = strings.TrimSpace(name)
	if name == "" {
		return time.Local, true
	}
	// The abbreviations first: EST and MST are also IANA names, fixed offsets
	// that would be an hour off in summer.
	if iana, ok := usZoneAbbrevs[strings.ToUpper(name)]; ok {
		name = iana
	}
	loc, err := time.LoadLocation(name)
	return loc, err == nil
}

// panelSlug is the stable slug of an extra window's title: lower case, letters
// and digits, single dashes.
func panelSlug(title string) string {
	var b strings.Builder
	dash := false
	for _, r := range strings.ToLower(title) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
			dash = false
		} else if !dash && b.Len() > 0 {
			b.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimRight(b.String(), "-")
}

// mergePanel reads the extras of the raw /usage panel output into the usage the
// status line gave (#547): factor notes become offers, window blocks that are
// not the status line's windows become extra windows. An empty raw (the panel
// was not captured on that path) returns base unchanged. The second return is
// the parts that looked like an offer but did not read; they are logged at
// debug level and never fail the read.
func mergePanel(raw []byte, base usage.Usage, now time.Time, logger *slog.Logger) (usage.Usage, []string) {
	if len(raw) == 0 {
		return base, nil
	}
	blocks, promos, panelDebug := parsePanel(renderScreen(raw), now)
	debug := append([]string(nil), panelDebug...)
	for _, d := range debug {
		logPanelPart(logger, d)
	}
	if len(blocks) == 0 {
		return base, debug
	}
	// Match the status line's windows to their blocks by title first: a reset
	// can be shared (a per-model window resets with the weekly one). Only for
	// a JSON window whose title was not found, keep the reset match, then the
	// order, as a fallback. A known title whose window the JSON did not give is
	// skipped: never an extra window, its notes unused.
	owner := make([]int, len(blocks)) // known window index per block, -1 when extra
	skipped := make([]bool, len(blocks))
	matched := make([]bool, len(base.QuotaWindows))
	for i := range owner {
		owner[i] = -1
	}
	windowByID := func(id string) int {
		for wi, w := range base.QuotaWindows {
			if w.ID == id {
				return wi
			}
		}
		return -1
	}
	for bi, b := range blocks {
		id, known := knownTitles[titleKey(b.title)]
		if !known {
			continue
		}
		wi := windowByID(id)
		if wi >= 0 && !matched[wi] {
			owner[bi], matched[wi] = wi, true
		} else {
			skipped[bi] = true
		}
	}
	for wi, w := range base.QuotaWindows {
		if matched[wi] || w.ResetsAt == nil {
			continue
		}
		for bi, b := range blocks {
			if owner[bi] >= 0 || skipped[bi] || b.resetsAt == nil {
				continue
			}
			d := b.resetsAt.Sub(*w.ResetsAt)
			if d < 0 {
				d = -d
			}
			if d <= resetMatchTolerance {
				owner[bi], matched[wi] = wi, true
				break
			}
		}
	}
	for wi := range base.QuotaWindows {
		if matched[wi] {
			continue
		}
		for bi := range blocks {
			if owner[bi] == -1 && !skipped[bi] {
				owner[bi], matched[wi] = wi, true
				break
			}
		}
	}
	// Factor notes become offers, one per distinct (factor, upTo).
	type offerKey struct {
		factor float64
		upTo   bool
	}
	offers := map[offerKey]*usage.Offer{}
	var order []offerKey
	addNote := func(note, windowID string) {
		note = strings.TrimSpace(note)
		m := factorNote.FindStringSubmatch(note)
		if m == nil {
			// A note holding a digit followed by x or × looks like a factor:
			// unreadable offer, logged. Anything else is ignored.
			if digitX.MatchString(note) {
				debug = append(debug, "factor note: "+note)
				logPanelPart(logger, debug[len(debug)-1])
			}
			return
		}
		f, err := strconv.ParseFloat(m[2], 64)
		if err != nil || f <= 0 || f > maxFactor {
			debug = append(debug, "factor note: "+note)
			logPanelPart(logger, debug[len(debug)-1])
			return
		}
		k := offerKey{f, m[1] != ""}
		o, seen := offers[k]
		if !seen {
			o = &usage.Offer{Label: note, Factor: f, UpTo: k.upTo, Source: usage.OfferProvider}
			offers[k] = o
			order = append(order, k)
		}
		o.Windows = append(o.Windows, windowID)
	}
	slugs := map[string]int{}
	for bi, b := range blocks {
		if skipped[bi] {
			continue
		}
		if wi := owner[bi]; wi >= 0 {
			for _, note := range b.notes {
				addNote(note, base.QuotaWindows[wi].ID)
			}
			continue
		}
		slug := panelSlug(b.title)
		if slug == "" {
			slug = "window"
		}
		if n := slugs[slug]; n > 0 {
			slugs[slug] = n + 1
			slug = slug + "-" + strconv.Itoa(n+1)
		} else {
			slugs[slug] = 1
		}
		id := "panel-" + slug
		total := 100.0
		// The period is unknown: billing-cycle with periodLength null, value only.
		base.QuotaWindows = append(base.QuotaWindows, usage.QuotaWindow{
			ID: id, Label: b.title, PeriodType: usage.PeriodBillingCycle, PeriodLength: nil,
			Unit: usage.UnitPercentage, Used: b.percent, Total: &total, ResetsAt: b.resetsAt,
		})
		for _, note := range b.notes {
			addNote(note, id)
		}
	}
	// The promotion lines give the offers their end. A line that names a factor
	// applies to every offer with that factor, whatever its "up to"; a line that
	// names none fills only the offers no naming line covered.
	covered := map[float64]bool{}
	for _, p := range promos {
		if !p.bad && p.hasNote {
			covered[p.factor] = true
		}
	}
	for _, p := range promos {
		if p.bad {
			continue
		}
		for _, k := range order {
			o, ok := offers[k]
			if !ok {
				continue
			}
			if p.hasNote {
				if k.factor != p.factor {
					continue
				}
			} else if covered[k.factor] {
				continue
			}
			o.EndsAt = p.end
		}
	}
	// A line that looked like a promotion line but did not read drops the offers
	// it names, but never removes an end another line already gave them.
	for _, p := range promos {
		if !p.bad {
			continue
		}
		for _, k := range order {
			o, ok := offers[k]
			if !ok || (p.hasNote && k.factor != p.factor) || o.EndsAt != nil {
				continue
			}
			delete(offers, k)
		}
	}
	if len(offers) > 0 {
		base.Offers = make([]usage.Offer, 0, len(offers))
		for _, k := range order {
			if o, ok := offers[k]; ok {
				base.Offers = append(base.Offers, *o)
			}
		}
	}
	return base, debug
}

// logPanelPart logs one unreadable panel part at debug level, like the credits
// drift evidence (#493): the panel shows it to the user, it holds no secret.
func logPanelPart(logger *slog.Logger, part string) {
	if logger == nil {
		return
	}
	logger.Debug("Claude /usage panel part not recognized", "part", part)
}
