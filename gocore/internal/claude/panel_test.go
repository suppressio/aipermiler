package claude_test

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/claude"
	"github.com/suppressio/aipermiler/gocore/internal/usage"
)

func slogLogger(w io.Writer) *slog.Logger {
	return slog.New(slog.NewTextHandler(w, &slog.HandlerOptions{Level: slog.LevelDebug}))
}

// Synthetic /usage panels as raw terminal output, hand-built with cursor moves
// and redraws; invented numbers only (#547).

// panelNow is 5:00pm in Europe/Rome on 2027-01-01.
var panelNow = time.Date(2027, 1, 1, 16, 0, 0, 0, time.UTC)

// panelBase is what the status line JSON gives: the two known windows, with the
// resets the panel fixtures show (9:30pm and Jan 6, 10pm Europe/Rome).
func panelBase() usage.Usage {
	five, seven, total := 5.0, 7.0, 100.0
	reset5 := time.Date(2027, 1, 1, 20, 30, 0, 0, time.UTC)
	reset7 := time.Date(2027, 1, 6, 21, 0, 0, 0, time.UTC)
	return usage.Usage{QuotaWindows: []usage.QuotaWindow{
		{ID: "claude-5h", Label: "5-hour limit", PeriodType: usage.PeriodRollingHours, PeriodLength: &five, Unit: usage.UnitPercentage, Used: 30, Total: &total, ResetsAt: &reset5},
		{ID: "claude-7d", Label: "7-day limit", PeriodType: usage.PeriodRollingDays, PeriodLength: &seven, Unit: usage.UnitPercentage, Used: 14, Total: &total, ResetsAt: &reset7},
	}}
}

var (
	// No offer, no extra window; a cursor move drops spaces like a real repaint.
	panelNoOffer = frame(
		" Usage",
		" Current\x1b[1Csession",
		"  ███\x1b[1C30%\x1b[1Cused",
		"  Resets 9:30pm (Europe/Rome) · 4h 7m of 5h",
		" Current week (all models)",
		"  ██ 14% used",
		"  Resets Jan 6, 10pm (Europe/Rome) · day 2 of 7",
	)
	// A factor note on each known window; the promotion line names "Up to 2x".
	panelOfferBoth = frame(
		" Usage",
		" Current session · 2x",
		"  ███ 30% used",
		"  Resets 9:30pm (Europe/Rome) · 4h 7m of 5h",
		" Current week (all models) · Up to 2x",
		"  ██ 14% used",
		"  Resets Jan 6, 10pm (Europe/Rome) · day 2 of 7",
		" Up to 2x usage until Jan 3, 4pm PT · Terms apply: …",
	)
	// An extra window with its own reset and an offer note on its title.
	panelExtraWindow = frame(
		" Usage",
		" Current session",
		"  ███ 30% used",
		"  Resets 9:30pm (Europe/Rome) · 4h 7m of 5h",
		" Current week (all models)",
		"  ██ 14% used",
		"  Resets Jan 6, 10pm (Europe/Rome) · day 2 of 7",
		" Fable week · Up to 2x",
		"  █ 7% used",
		"  Resets Jan 9, 10pm (Europe/Rome)",
		" Up to 2x usage until Jan 12, 4pm PT · Terms apply",
	)
	// A note but no promotion line: the offer has no end.
	panelOfferNoEnd = frame(
		" Usage",
		" Current session · 2x",
		"  ███ 30% used",
		"  Resets 9:30pm (Europe/Rome) · 4h 7m of 5h",
		" Current week (all models)",
		"  ██ 14% used",
		"  Resets Jan 6, 10pm (Europe/Rome) · day 2 of 7",
	)
	// An unreadable factor note (0x) and an unreadable offer end (unknown zone).
	panelUnreadableOffer = frame(
		" Usage",
		" Current session · 0x",
		"  ███ 30% used",
		"  Resets 9:30pm (Europe/Rome) · 4h 7m of 5h",
		" Current week (all models) · Up to 2x",
		"  ██ 14% used",
		"  Resets Jan 6, 10pm (Europe/Rome) · day 2 of 7",
		" Up to 2x usage until Jan 3, 4pm XX · Terms apply",
	)
	// The promotion line wrapped over two lines.
	panelWrappedPromo = frame(
		" Usage",
		" Current session · 2x",
		"  ███ 30% used",
		"  Resets 9:30pm (Europe/Rome) · 4h 7m of 5h",
		" Current week (all models) · Up to 2x",
		"  ██ 14% used",
		"  Resets Jan 6, 10pm (Europe/Rome) · day 2 of 7",
		" Up to 2x usage until Jan 3,",
		" 4pm PT · Terms apply: …",
	)
	// The extra window's percent is redrawn in place; the older frame had 5%.
	panelRedraw = frame(
		" Usage",
		" Current session",
		"  ███ 12% used",
		"  Resets 9:30pm (Europe/Rome) · 4h 7m of 5h",
		" Current week (all models)",
		"  ██ 14% used",
		"  Resets Jan 6, 10pm (Europe/Rome) · day 2 of 7",
		" Bonus pool",
		"  █ 5% used",
	) + "\x1b[3;1H\x1b[2K  ██ 30% used" + "\x1b[9;1H\x1b[2K  █ 9% used"
	// A full redraw without the extra window the older frame had.
	panelRedrawClear = frame(
		" Usage",
		" Current session",
		"  ███ 12% used",
		"  Resets 9:30pm (Europe/Rome) · 4h 7m of 5h",
		" Bonus pool",
		"  █ 5% used",
	) + panelNoOffer
	// The Session cost block, the Usage credits block and the breakdown are not
	// windows: told apart by shape (no "N% used" line, or an amounts line after).
	panelOtherBlocks = frame(
		" Usage",
		" Session",
		"  Total cost: $0.0000",
		"  Duration: 2m 5s",
		" Current session",
		"  ███ 30% used",
		"  Resets 9:30pm (Europe/Rome) · 4h 7m of 5h",
		" Current week (all models)",
		"  ██ 14% used",
		"  Resets Jan 6, 10pm (Europe/Rome) · day 2 of 7",
		" Usage credits",
		"  █████ 9% used",
		"  $1.00 / $10.00 spent · Resets Dec 1 (Europe/Rome)",
		" What's contributing",
		"  Synthetic model  1.2M tokens (30%)",
		"  Other model  500k tokens (12%)",
	)
	// Two extra windows with similar titles.
	panelTwoExtras = frame(
		" Usage",
		" Current session",
		"  ███ 30% used",
		"  Resets 9:30pm (Europe/Rome) · 4h 7m of 5h",
		" Current week (all models)",
		"  ██ 14% used",
		"  Resets Jan 6, 10pm (Europe/Rome) · day 2 of 7",
		" Bonus pool",
		"  █ 5% used",
		"  Resets Jan 8, 10pm (Europe/Rome)",
		" Bonus pool 2",
		"  ██ 11% used",
	)
	// Two extra windows whose titles slug to the same id.
	panelClash = frame(
		" Usage",
		" Current session",
		"  ███ 30% used",
		"  Resets 9:30pm (Europe/Rome) · 4h 7m of 5h",
		" Current week (all models)",
		"  ██ 14% used",
		"  Resets Jan 6, 10pm (Europe/Rome) · day 2 of 7",
		" Data pack",
		"  █ 5% used",
		" data-pack",
		"  ██ 6% used",
	)
	// An extra window whose reset carries the year and minutes.
	panelExtraYearReset = frame(
		" Usage",
		" Current session",
		"  ███ 30% used",
		"  Resets 9:30pm (Europe/Rome) · 4h 7m of 5h",
		" Current week (all models)",
		"  ██ 14% used",
		"  Resets Jan 6, 10pm (Europe/Rome) · day 2 of 7",
		" Extra pool",
		"  █ 8% used",
		"  Resets Jan 9, 2027, 10:30pm (Europe/Rome)",
	)
)

// panelPromoOnly builds a panel with one note on the session and the given
// promotion line (no note: it names every offer).
func panelPromoOnly(promo string) string {
	return frame(
		" Usage",
		" Current session · 2x",
		"  ███ 30% used",
		"  Resets 9:30pm (Europe/Rome) · 4h 7m of 5h",
		" Current week (all models)",
		"  ██ 14% used",
		"  Resets Jan 6, 10pm (Europe/Rome) · day 2 of 7",
		promo,
	)
}

// panelResetOnly builds a panel whose extra window carries the given reset line.
func panelResetOnly(resetLine string) string {
	return frame(
		" Usage",
		" Current session",
		"  ███ 30% used",
		"  Resets 9:30pm (Europe/Rome) · 4h 7m of 5h",
		" Current week (all models)",
		"  ██ 14% used",
		"  Resets Jan 6, 10pm (Europe/Rome) · day 2 of 7",
		" Extra pool",
		"  █ 8% used",
		"  "+resetLine,
	)
}

var (
	// A reset can be shared: the per-model window resets with the weekly one,
	// so the known windows are matched by title, not by reset.
	panelSharedReset = frame(
		" Usage",
		" Current session",
		"  ███ 30% used",
		"  Resets Jan 6, 10pm (Europe/Rome) · 4h 7m of 5h",
		" Current week (all models)",
		"  ██ 14% used",
		"  Resets Jan 6, 10pm (Europe/Rome) · day 2 of 7",
		" Fable week",
		"  █ 7% used",
		"  Resets Jan 6, 10pm (Europe/Rome)",
	)
	// The status line JSON carried only the 5-hour window: the weekly block is
	// a known title whose window the JSON did not give — skipped, not an extra,
	// and its note is not used.
	panelWeekNotInJSON = frame(
		" Usage",
		" Current session",
		"  ███ 30% used",
		"  Resets 9:30pm (Europe/Rome) · 4h 7m of 5h",
		" Current week (all models) · Up to 2x",
		"  ██ 14% used",
		"  Resets Jan 6, 10pm (Europe/Rome) · day 2 of 7",
	)
	// A naming end line applies to every offer with that factor; a line that
	// names none fills only the offers no naming line covered.
	panelTwoFactors = frame(
		" Usage",
		" Current session · 2x",
		"  ███ 30% used",
		"  Resets 9:30pm (Europe/Rome) · 4h 7m of 5h",
		" Current week (all models) · Up to 3x",
		"  ██ 14% used",
		"  Resets Jan 6, 10pm (Europe/Rome) · day 2 of 7",
		" 2x usage until Jan 3, 4pm PT · Terms",
		" Offer until Jan 10, 4pm PT · Terms",
	)
	// An unreadable end line never removes an end another line gave.
	panelBadLineAfterGood = frame(
		" Usage",
		" Current session · 2x",
		"  ███ 30% used",
		"  Resets 9:30pm (Europe/Rome) · 4h 7m of 5h",
		" Current week (all models)",
		"  ██ 14% used",
		"  Resets Jan 6, 10pm (Europe/Rome) · day 2 of 7",
		" 2x usage until Jan 3, 4pm PT · Terms",
		" 2x usage until Jan 3, 4pm XX · Terms",
	)
	// Several notes on one title; the multiplication sign; an unreadable one.
	panelMultiNotes = frame(
		" Usage",
		" Current session · 2x · new",
		"  ███ 30% used",
		"  Resets 9:30pm (Europe/Rome) · 4h 7m of 5h",
		" Current week (all models) · Up to 3× · extra",
		"  ██ 14% used",
		"  Resets Jan 6, 10pm (Europe/Rome) · day 2 of 7",
	)
	panelBadNote = frame(
		" Usage",
		" Current session · 0x · extra",
		"  ███ 30% used",
		"  Resets 9:30pm (Europe/Rome) · 4h 7m of 5h",
		" Current week (all models)",
		"  ██ 14% used",
		"  Resets Jan 6, 10pm (Europe/Rome) · day 2 of 7",
	)
	// The real layout seen on Linux 2027-01-01 (invented numbers), as raw output
	// with cursor moves, after an older frame with other values.
	panelRealLayout = frame(
		" Usage",
		" Current session",
		"  ██ 12% used",
		"  Resets 2:30am (Europe/Rome) · 39m of 5h",
	) + frame(
		" Settings  Status  Config  Usage  Stats",
		" ⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿⣿",
		" Current\x1b[1Csession · 2x",
		" ██████┃██████▌\x1b[10C40%\x1b[1Cused",
		" Resets 2:30am (Europe/Rome) · 39m of 5h",
		" Current week (all models) · Up to 2x",
		" ██████████▌\x1b[3C┃\x1b[36C12%\x1b[1Cused",
		" Resets Jan 6, 10pm (Europe/Rome) · day 3 of 7",
		" Up to 2x usage until Jan 3, 4pm PT · Terms apply: example.com/terms",
		" What's contributing to your usage?",
		" Approximate · sessions on this computer only",
		" Last 24h · shares overlap",
		" 70%  Start fresh when you switch tasks · run /clear",
		" 15%  Run fewer sessions at once · up to 4 at once",
		" Skills                  % of usage",
		" /example                        2%",
		" Usage credits",
		" Usage credits are off · /usage-credits to turn them on",
		" Session",
		" Estimated cost:         $0.0000",
		" Usage:                  0 input, 0 output, 0 cache read, 0 cache write",
		" ←/→ to switch · d to show day · w to show week · esc to close",
	)
)

func offerString(o usage.Offer) string {
	bound := func(t *time.Time) string {
		if t == nil {
			return "-"
		}
		return t.UTC().Format(time.RFC3339)
	}
	return fmt.Sprintf("%s|%v|%v|%v|%s|%s|%s", o.Label, o.Factor, o.UpTo, o.Windows, bound(o.StartsAt), bound(o.EndsAt), o.Source)
}

func TestMergePanel(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		raw     string
		now     time.Time
		windows int // total windows after the merge
		offers  []string
		debug   int
	}{
		{"no offer", panelNoOffer, panelNow, 2, nil, 0},
		{"offer on both windows", panelOfferBoth, panelNow, 2, []string{
			"2x|2|false|[claude-5h]|-|2027-01-04T00:00:00Z|provider",
			"Up to 2x|2|true|[claude-7d]|-|2027-01-04T00:00:00Z|provider",
		}, 0},
		{"extra window with its own reset and note", panelExtraWindow, panelNow, 3, []string{
			"Up to 2x|2|true|[panel-fable-week]|-|2027-01-13T00:00:00Z|provider",
		}, 0},
		{"offer with no end", panelOfferNoEnd, panelNow, 2, []string{
			"2x|2|false|[claude-5h]|-|-|provider",
		}, 0},
		{"unreadable offer", panelUnreadableOffer, panelNow, 2, nil, 2},
		{"wrapped promotion line", panelWrappedPromo, panelNow, 2, []string{
			"2x|2|false|[claude-5h]|-|2027-01-04T00:00:00Z|provider",
			"Up to 2x|2|true|[claude-7d]|-|2027-01-04T00:00:00Z|provider",
		}, 0},
		{"redraw in place", panelRedraw, panelNow, 3, nil, 0},
		{"full redraw drops the extra", panelRedrawClear, panelNow, 2, nil, 0},
		{"credits, session and breakdown are not windows", panelOtherBlocks, panelNow, 2, nil, 0},
		{"two similar extra titles", panelTwoExtras, panelNow, 4, nil, 0},
		{"slug clash", panelClash, panelNow, 4, nil, 0},
		{"extra reset with year and minutes", panelExtraYearReset, panelNow, 3, nil, 0},
		{"end before the daylight saving change", panelPromoOnly(" Offer until Mar 13, 3am PT · Terms"), time.Date(2027, 3, 10, 12, 0, 0, 0, time.UTC), 2, []string{
			"2x|2|false|[claude-5h]|-|2027-03-13T11:00:00Z|provider",
		}, 0},
		{"end after the daylight saving change", panelPromoOnly(" Offer until Mar 14, 3am PT · Terms"), time.Date(2027, 3, 10, 12, 0, 0, 0, time.UTC), 2, []string{
			"2x|2|false|[claude-5h]|-|2027-03-14T10:00:00Z|provider",
		}, 0},
		{"end across the turn of the year", panelPromoOnly(" Offer until Jan 3, 4pm PT · Terms"), time.Date(2026, 12, 31, 23, 0, 0, 0, time.UTC), 2, []string{
			"2x|2|false|[claude-5h]|-|2027-01-04T00:00:00Z|provider",
		}, 0},
		{"stale panel: the end passed less than a day ago is not next year", panelPromoOnly(" Offer until Jan 3, 4pm PT · Terms"), time.Date(2027, 1, 4, 1, 0, 0, 0, time.UTC), 2, []string{
			"2x|2|false|[claude-5h]|-|2027-01-04T00:00:00Z|provider",
		}, 0},
		{"an end line with the multiplication sign names its factor", panelPromoOnly(" 3× usage until Jan 3, 4pm PT · Terms"), panelNow, 2, []string{
			"2x|2|false|[claude-5h]|-|-|provider",
		}, 0},
		{"a standard-time abbreviation in summer follows the zone", panelPromoOnly(" Offer until Jul 3, 4pm EST · Terms"), time.Date(2027, 7, 1, 12, 0, 0, 0, time.UTC), 2, []string{
			"2x|2|false|[claude-5h]|-|2027-07-03T20:00:00Z|provider",
		}, 0},
		{"end with year and minutes", panelPromoOnly(" Offer until Jan 3, 2027, 4:30pm PT · Terms"), panelNow, 2, []string{
			"2x|2|false|[claude-5h]|-|2027-01-04T00:30:00Z|provider",
		}, 0},
		{"end at 12am", panelPromoOnly(" Offer until Jan 3, 12am PT · Terms"), panelNow, 2, []string{
			"2x|2|false|[claude-5h]|-|2027-01-03T08:00:00Z|provider",
		}, 0},
		{"end last year across the turn of the year, backwards", panelPromoOnly(" Offer until Dec 31, 11pm (UTC) · Terms"), time.Date(2027, 1, 1, 1, 0, 0, 0, time.UTC), 2, []string{
			"2x|2|false|[claude-5h]|-|2026-12-31T23:00:00Z|provider",
		}, 0},
		{"a naming end line applies to every offer with that factor", panelTwoFactors, panelNow, 2, []string{
			"2x|2|false|[claude-5h]|-|2027-01-04T00:00:00Z|provider",
			"Up to 3x|3|true|[claude-7d]|-|2027-01-11T00:00:00Z|provider",
		}, 0},
		{"an unreadable end line never removes a given end", panelBadLineAfterGood, panelNow, 2, []string{
			"2x|2|false|[claude-5h]|-|2027-01-04T00:00:00Z|provider",
		}, 1},
		{"several notes on one title, multiplication sign", panelMultiNotes, panelNow, 2, []string{
			"2x|2|false|[claude-5h]|-|-|provider",
			"Up to 3×|3|true|[claude-7d]|-|-|provider",
		}, 0},
		{"an unreadable note is logged, the rest ignored", panelBadNote, panelNow, 2, nil, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, debug := claude.MergePanelForTest([]byte(tt.raw), panelBase(), tt.now, nil)
			if len(got.QuotaWindows) != tt.windows {
				t.Fatalf("windows = %d (%v), want %d", len(got.QuotaWindows), got.QuotaWindows, tt.windows)
			}
			if len(got.Offers) != len(tt.offers) {
				t.Fatalf("offers = %v, want %v", got.Offers, tt.offers)
			}
			for i, o := range got.Offers {
				if s := offerString(o); s != tt.offers[i] {
					t.Errorf("offer %d = %s, want %s", i, s, tt.offers[i])
				}
			}
			if len(debug) != tt.debug {
				t.Errorf("debug = %q, want %d entries", debug, tt.debug)
			}
		})
	}
}

// The extra windows carry what the panel shows: id, label, value, reset.
func TestMergePanelExtraWindowFields(t *testing.T) {
	t.Parallel()
	got, _ := claude.MergePanelForTest([]byte(panelExtraWindow), panelBase(), panelNow, nil)
	if len(got.QuotaWindows) != 3 {
		t.Fatalf("windows = %d", len(got.QuotaWindows))
	}
	w := got.QuotaWindows[2]
	wantReset := time.Date(2027, 1, 9, 21, 0, 0, 0, time.UTC) // Jan 9, 10pm Europe/Rome
	if w.ID != "panel-fable-week" || w.Label != "Fable week" || w.PeriodType != usage.PeriodBillingCycle ||
		w.PeriodLength != nil || w.Unit != usage.UnitPercentage || w.Used != 7 || w.Total == nil || *w.Total != 100 ||
		w.ResetsAt == nil || !w.ResetsAt.Equal(wantReset) {
		t.Fatalf("extra window = %+v, reset = %v", w, w.ResetsAt)
	}
}

func TestMergePanelExtraWindowResetWithYear(t *testing.T) {
	t.Parallel()
	got, _ := claude.MergePanelForTest([]byte(panelExtraYearReset), panelBase(), panelNow, nil)
	if len(got.QuotaWindows) != 3 {
		t.Fatalf("windows = %d", len(got.QuotaWindows))
	}
	w := got.QuotaWindows[2]
	want := time.Date(2027, 1, 9, 21, 30, 0, 0, time.UTC)
	if w.ResetsAt == nil || !w.ResetsAt.Equal(want) {
		t.Fatalf("reset = %v, want %v", w.ResetsAt, want)
	}
}

// The redrawn extra window carries the last frame's value, not the older one's.
func TestMergePanelRedrawUsesTheLastFrame(t *testing.T) {
	t.Parallel()
	got, _ := claude.MergePanelForTest([]byte(panelRedraw), panelBase(), panelNow, nil)
	if len(got.QuotaWindows) != 3 {
		t.Fatalf("windows = %d", len(got.QuotaWindows))
	}
	w := got.QuotaWindows[2]
	if w.ID != "panel-bonus-pool" || w.Used != 9 {
		t.Fatalf("extra = %+v, want panel-bonus-pool used 9", w)
	}
}

// Similar titles slug to distinct ids.
func TestMergePanelSimilarTitles(t *testing.T) {
	t.Parallel()
	got, _ := claude.MergePanelForTest([]byte(panelTwoExtras), panelBase(), panelNow, nil)
	ids := []string{got.QuotaWindows[2].ID, got.QuotaWindows[3].ID}
	if ids[0] != "panel-bonus-pool" || ids[1] != "panel-bonus-pool-2" {
		t.Fatalf("ids = %v", ids)
	}
	got, _ = claude.MergePanelForTest([]byte(panelClash), panelBase(), panelNow, nil)
	ids = []string{got.QuotaWindows[2].ID, got.QuotaWindows[3].ID}
	if ids[0] != "panel-data-pack" || ids[1] != "panel-data-pack-2" {
		t.Fatalf("clashing ids = %v", ids)
	}
}

// The known windows are matched by title first, so a reset shared with another
// block cannot steal the weekly window.
func TestMergePanelSharedResetMatchesByTitle(t *testing.T) {
	t.Parallel()
	got, _ := claude.MergePanelForTest([]byte(panelSharedReset), panelBase(), panelNow, nil)
	if len(got.QuotaWindows) != 3 {
		t.Fatalf("windows = %+v", got.QuotaWindows)
	}
	if got.QuotaWindows[0].ID != "claude-5h" || got.QuotaWindows[1].ID != "claude-7d" {
		t.Fatalf("known windows = %v, %v", got.QuotaWindows[0].ID, got.QuotaWindows[1].ID)
	}
	w := got.QuotaWindows[2]
	want := time.Date(2027, 1, 6, 21, 0, 0, 0, time.UTC)
	if w.ID != "panel-fable-week" || w.Used != 7 || w.ResetsAt == nil || !w.ResetsAt.Equal(want) {
		t.Fatalf("extra = %+v", w)
	}
}

// A known title whose window the status line JSON did not give is skipped:
// never an extra window, and its factor note is not used.
func TestMergePanelKnownTitleNotInJSONIsSkipped(t *testing.T) {
	t.Parallel()
	base := panelBase()
	base.QuotaWindows = base.QuotaWindows[:1] // only claude-5h
	got, debug := claude.MergePanelForTest([]byte(panelWeekNotInJSON), base, panelNow, nil)
	if len(got.QuotaWindows) != 1 || got.QuotaWindows[0].ID != "claude-5h" {
		t.Fatalf("windows = %+v", got.QuotaWindows)
	}
	if len(got.Offers) != 0 {
		t.Fatalf("offers = %v, the weekly note must not be used", got.Offers)
	}
	if len(debug) != 0 {
		t.Fatalf("debug = %q", debug)
	}
}

// A time without a date is tonight's, not this morning's; one that passed less
// than an hour ago is a stale panel and stays in the past.
func TestMergePanelTimeOnlyReset(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		now  time.Time
		want time.Time
	}{
		{"read at 23:00, resets 12:10am: tonight", time.Date(2027, 1, 1, 23, 0, 0, 0, time.UTC), time.Date(2027, 1, 2, 0, 10, 0, 0, time.UTC)},
		{"read at 00:40, passed 30 minutes ago: stale panel, stays in the past", time.Date(2027, 1, 2, 0, 40, 0, 0, time.UTC), time.Date(2027, 1, 2, 0, 10, 0, 0, time.UTC)},
		{"read at 00:05, still ahead: today", time.Date(2027, 1, 2, 0, 5, 0, 0, time.UTC), time.Date(2027, 1, 2, 0, 10, 0, 0, time.UTC)},
		{"across the local day change", time.Date(2027, 1, 1, 23, 30, 0, 0, time.UTC), time.Date(2027, 1, 2, 0, 10, 0, 0, time.UTC)},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, _ := claude.MergePanelForTest([]byte(panelResetOnly("Resets 12:10am (UTC)")), panelBase(), tt.now, nil)
			if len(got.QuotaWindows) != 3 {
				t.Fatalf("windows = %d", len(got.QuotaWindows))
			}
			reset := got.QuotaWindows[2].ResetsAt
			if reset == nil || !reset.Equal(tt.want) {
				t.Fatalf("reset = %v, want %v", reset, tt.want)
			}
		})
	}
}

// The whole result of the real layout: two windows, no extra, two offers with
// the same end (the one promotion line names the factor, whatever the "up to").
func TestMergePanelRealLayout(t *testing.T) {
	t.Parallel()
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	got, debug := claude.MergePanelForTest([]byte(panelRealLayout), panelBase(), now, nil)
	if len(debug) != 0 {
		t.Fatalf("debug = %q", debug)
	}
	if len(got.QuotaWindows) != 2 || got.QuotaWindows[0].ID != "claude-5h" || got.QuotaWindows[1].ID != "claude-7d" {
		t.Fatalf("windows = %+v", got.QuotaWindows)
	}
	want := []string{
		"2x|2|false|[claude-5h]|-|2027-01-04T00:00:00Z|provider",
		"Up to 2x|2|true|[claude-7d]|-|2027-01-04T00:00:00Z|provider",
	}
	if len(got.Offers) != len(want) {
		t.Fatalf("offers = %v", got.Offers)
	}
	for i, o := range got.Offers {
		if s := offerString(o); s != want[i] {
			t.Errorf("offer %d = %s, want %s", i, s, want[i])
		}
	}
}

// Without extras the output is byte-identical to today: no "offers" key at all.
func TestMergePanelWithoutExtrasIsUnchanged(t *testing.T) {
	t.Parallel()
	base := panelBase()
	before, err := json.Marshal(base)
	if err != nil {
		t.Fatal(err)
	}
	got, debug := claude.MergePanelForTest([]byte(panelNoOffer), base, panelNow, nil)
	after, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatalf("changed:\n got %s\nwant %s", after, before)
	}
	if len(debug) != 0 {
		t.Fatalf("debug = %q", debug)
	}
	// An empty capture (the panel was not read on that path) changes nothing.
	got, debug = claude.MergePanelForTest(nil, base, panelNow, nil)
	after, _ = json.Marshal(got)
	if string(before) != string(after) || len(debug) != 0 {
		t.Fatalf("empty raw: %s, debug %q", after, debug)
	}
}

// The unreadable parts are logged at debug level, like the credits drift (#493).
func TestMergePanelLogsUnreadableParts(t *testing.T) {
	t.Parallel()
	var buf strings.Builder
	logger := slogLogger(&buf)
	got, debug := claude.MergePanelForTest([]byte(panelUnreadableOffer), panelBase(), panelNow, logger)
	if len(got.QuotaWindows) != 2 || len(got.Offers) != 0 {
		t.Fatalf("windows = %d, offers = %v; want 2 windows and no offer", len(got.QuotaWindows), got.Offers)
	}
	if len(debug) != 2 || !strings.Contains(buf.String(), "panel part not recognized") ||
		!strings.Contains(buf.String(), "0x") || !strings.Contains(buf.String(), "XX") {
		t.Fatalf("debug = %q, log = %q", debug, buf.String())
	}
}

// The probe keeps the raw panel output for the render, besides the normalized one.
func TestDriveKeepsTheRawPanel(t *testing.T) {
	t.Parallel()
	f := newFake(screenPrompt, signedIn)
	raw, err := claude.PanelRawForTest(context.Background(), f)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "\x1b[2J") || !strings.Contains(string(raw), "12%") {
		t.Fatalf("raw = %q", raw)
	}
}

// panelFetchExtras is a full panel for the provider-level test; dates carry the
// year so the expectation does not depend on the day the test runs.
var panelFetchExtras = frame(
	" Usage",
	" Current session · 2x",
	"  ███ 23% used",
	"  Resets 10:10pm (UTC)",
	" Current week (all models)",
	"  ██ 41% used",
	"  Resets Nov 7, 5pm (UTC)",
	" Extra pool · Up to 3x",
	"  █ 8% used",
	"  Resets Nov 9, 2027, 5pm (UTC)",
	" Up to 3x usage until Jan 3, 2027, 4pm PT · Terms apply",
)

// The status line path: the two windows come from the JSON, the panel adds the
// extra window and the offers.
func TestFetchReadsPanelExtras(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	start := func(_ string, args, _ []string, dir string) (claude.Terminal, error) {
		sink := sinkPath(t, statusLineCommand(t, args))
		runStatusLine(t, sink, withStatus(t, testdata(t, "statusline-2.1.316-start"), dir, ""))
		return newFake(screenPrompt, func(f *fake, key string) {
			if key == "\x1b" {
				runStatusLine(t, sink, withStatus(t, testdata(t, "statusline-2.1.316"), dir, ""))
			}
			showPanel(f, key, panelFetchExtras)
		}), nil
	}
	p := claude.ProviderForTest(start, func() []byte { return []byte(`{"loggedIn":true}`) }, base, "/synthetic/core")
	fs := flag.NewFlagSet("usage", flag.ContinueOnError)
	p.BindFlags(fs)
	if err := fs.Parse([]string{"--claude-bin", nativeStub(t)}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	got, err := p.Fetch(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.QuotaWindows) != 3 {
		t.Fatalf("windows = %+v", got.QuotaWindows)
	}
	extra := got.QuotaWindows[2]
	wantReset := time.Date(2027, 11, 9, 17, 0, 0, 0, time.UTC)
	if extra.ID != "panel-extra-pool" || extra.Label != "Extra pool" || extra.Used != 8 ||
		extra.ResetsAt == nil || !extra.ResetsAt.Equal(wantReset) {
		t.Fatalf("extra = %+v", extra)
	}
	if len(got.Offers) != 2 {
		t.Fatalf("offers = %v", got.Offers)
	}
	for _, o := range got.Offers {
		s := offerString(o)
		switch s {
		case "2x|2|false|[claude-5h]|-|-|provider":
		case "Up to 3x|3|true|[panel-extra-pool]|-|2027-01-04T00:00:00Z|provider":
		default:
			t.Errorf("unexpected offer %s", s)
		}
	}
}

// A panel without extras gives exactly today's output: two windows, no offers key.
func TestFetchPlainPanelUnchanged(t *testing.T) {
	t.Parallel()
	base := t.TempDir()
	start := func(_ string, args, _ []string, dir string) (claude.Terminal, error) {
		sink := sinkPath(t, statusLineCommand(t, args))
		runStatusLine(t, sink, withStatus(t, testdata(t, "statusline-2.1.316-start"), dir, ""))
		return newFake(screenPrompt, func(f *fake, key string) {
			if key == "\x1b" {
				runStatusLine(t, sink, withStatus(t, testdata(t, "statusline-2.1.316"), dir, ""))
			}
			showPanel(f, key, screenPanel)
		}), nil
	}
	p := claude.ProviderForTest(start, func() []byte { return []byte(`{"loggedIn":true}`) }, base, "/synthetic/core")
	fs := flag.NewFlagSet("usage", flag.ContinueOnError)
	p.BindFlags(fs)
	if err := fs.Parse([]string{"--claude-bin", nativeStub(t)}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	got, err := p.Fetch(ctx, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.QuotaWindows) != 2 || len(got.Offers) != 0 {
		t.Fatalf("windows = %d, offers = %v", len(got.QuotaWindows), got.Offers)
	}
	data, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "offers") {
		t.Fatalf("offers key in %s", data)
	}
}
