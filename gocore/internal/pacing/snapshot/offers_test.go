package snapshot_test

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/pacing/pace"
	"github.com/suppressio/aipermiler/gocore/internal/pacing/quotaperiod"
	"github.com/suppressio/aipermiler/gocore/internal/pacing/snapshot"
	"github.com/suppressio/aipermiler/gocore/internal/usage"
)

// The snapshot records the read like the refresh loop does: with an offer in
// force, the sample carries its factor and the day's point its work; without
// offers the history is byte-identical to before (#545). A window of unknown
// kind shows its value and is not paced, but is recorded like any other.
func TestBuildRecordsTheFactorInForce(t *testing.T) {
	t.Parallel()
	now := at(t, time.October, 20, 10, 0)

	t.Run("with a provider offer", func(t *testing.T) {
		t.Parallel()
		in := scenario(t, now, 34)
		today(t, &in, 30, now.Add(-30*time.Minute)) // the day started at 30
		in.Response.Offers = []usage.Offer{{
			Label: "2x", Factor: 2, Windows: []string{"monthly"}, Source: usage.OfferProvider,
			StartsAt: ptrTime(now.Add(-time.Hour)), EndsAt: ptrTime(now.Add(time.Hour)),
		}}
		res := snapshot.Build(in)
		state := res.History["monthly"]
		if len(state.RecentSamples) != 2 || state.RecentSamples[1].Factor == nil || *state.RecentSamples[1].Factor != 2 {
			t.Errorf("samples = %+v, want the last one with factor 2", state.RecentSamples)
		}
		if len(state.DailyUsage) != 1 || state.DailyUsage[0].Work == nil || *state.DailyUsage[0].Work != 8 { // (34-30)*2
			t.Errorf("daily = %+v, want work 8", state.DailyUsage)
		}
		// The pacing quantities are unchanged: recorded only (#545).
		w := res.Account.Windows[0]
		if !w.HasUsedToday || w.UsedToday != 4 {
			t.Errorf("usedToday = %v (has %v), want 4 (no offer applied to the pacing)", w.UsedToday, w.HasUsedToday)
		}
	})

	t.Run("manual offers apply when the provider reports none", func(t *testing.T) {
		t.Parallel()
		in := scenario(t, now, 34)
		today(t, &in, 30, now.Add(-30*time.Minute))
		in.ManualOffers = []usage.Offer{{Label: "manual 3x", Factor: 3, Windows: []string{"monthly"}, Source: usage.OfferManual}}
		res := snapshot.Build(in)
		state := res.History["monthly"]
		if len(state.DailyUsage) != 1 || state.DailyUsage[0].Work == nil || *state.DailyUsage[0].Work != 12 { // (34-30)*3
			t.Errorf("daily = %+v, want work 12", state.DailyUsage)
		}
	})

	t.Run("no offer: no work, byte-identical history", func(t *testing.T) {
		t.Parallel()
		in := scenario(t, now, 34)
		res := snapshot.Build(in)
		state := res.History["monthly"]
		if len(state.DailyUsage) != 1 || state.DailyUsage[0].Work != nil {
			t.Errorf("daily = %+v, want no work", state.DailyUsage)
		}
		if len(state.RecentSamples) != 1 || state.RecentSamples[0].Factor != nil {
			t.Errorf("samples = %+v, want no factor", state.RecentSamples)
		}
		data, err := json.Marshal(state)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "work") || strings.Contains(string(data), "factor") {
			t.Errorf("history carries the new keys without an offer: %s", data)
		}
	})

	// A window whose period is unknown declares billing-cycle with a null
	// periodLength (the contract's idiom, as budget.hasPacing read it before
	// #545): it shows its value and gets no pace, projection, over-use or
	// under-use notice — with and without a reset.
	t.Run("a billing-cycle window of unknown length is value only", func(t *testing.T) {
		t.Parallel()
		for _, reset := range []time.Time{{}, at(t, time.November, 1, 0, 0)} {
			in := scenario(t, now, 34)
			in.Response.Windows = append(in.Response.Windows, snapshot.Window{
				ID: "bonus", Kind: quotaperiod.BillingCycle, Length: 0, Unit: pace.Percentage, Used: 12, ResetsAt: reset,
			})
			res := snapshot.Build(in)
			bonus := res.Account.Windows[1]
			if bonus.ID != "bonus" || !bonus.HasUsed || bonus.Used != 12 {
				t.Errorf("reset %v: bonus window = %+v, want its value shown", reset, bonus)
			}
			// (baseline/usedToday are the value's own readings, not pacing)
			if bonus.Units != nil || bonus.HasPacePercent || bonus.HasEfficiency || bonus.HasTodayBudget ||
				bonus.Summary != nil || bonus.Overuse != nil || bonus.Underuse != nil ||
				bonus.Redistribution != nil || bonus.HasIdealUsed || bonus.Tip != nil || bonus.PaceAlert {
				t.Errorf("reset %v: bonus window paced: %+v", reset, bonus)
			}
			if reset.IsZero() {
				if bonus.HasDaysToReset {
					t.Errorf("without a reset the window has daysToReset: %+v", bonus)
				}
			} else if !bonus.HasDaysToReset {
				t.Errorf("with a reset the window has no daysToReset: %+v", bonus)
			}
			// Its history is recorded like any other window's.
			state := res.History["bonus"]
			if len(state.DailyUsage) != 1 || len(state.RecentSamples) != 1 {
				t.Errorf("reset %v: bonus history = %+v", reset, state)
			}
		}
	})
}

func ptrTime(t time.Time) *time.Time { return &t }

// The window snapshot carries the offer in force now (usage.OfferAt, #548):
// the one the service reports as pacing.windows[].offer, nil when none is in
// force — on a paced window and on one without a utilization alike.
func TestBuildReportsTheOfferInForce(t *testing.T) {
	t.Parallel()
	now := at(t, time.October, 20, 10, 0)
	provider := usage.Offer{
		Label: "2x", Factor: 2, UpTo: true, Windows: []string{"monthly"}, Source: usage.OfferProvider,
		StartsAt: ptrTime(now.Add(-time.Hour)), EndsAt: ptrTime(now.Add(time.Hour)),
	}
	manual := usage.Offer{Label: "manual 3x", Factor: 3, Windows: []string{"monthly"}, Source: usage.OfferManual}

	t.Run("provider offer in force", func(t *testing.T) {
		t.Parallel()
		in := scenario(t, now, 34)
		in.Response.Offers = []usage.Offer{provider}
		in.ManualOffers = []usage.Offer{manual}
		w := snapshot.Build(in).Account.Windows[0]
		if w.Offer == nil || w.Offer.Label != "2x" || w.Offer.Factor != 2 || !w.Offer.UpTo || w.Offer.Source != usage.OfferProvider {
			t.Errorf("Offer = %+v, want the provider 2x offer", w.Offer)
		}
	})

	t.Run("manual when the provider reports none", func(t *testing.T) {
		t.Parallel()
		in := scenario(t, now, 34)
		in.ManualOffers = []usage.Offer{manual}
		w := snapshot.Build(in).Account.Windows[0]
		if w.Offer == nil || w.Offer.Label != "manual 3x" || w.Offer.Source != usage.OfferManual {
			t.Errorf("Offer = %+v, want the manual offer", w.Offer)
		}
	})

	t.Run("none in force", func(t *testing.T) {
		t.Parallel()
		in := scenario(t, now, 34)
		in.Response.Offers = []usage.Offer{{
			Label: "ended", Factor: 2, Windows: []string{"monthly"}, Source: usage.OfferProvider,
			StartsAt: ptrTime(now.Add(-2 * time.Hour)), EndsAt: ptrTime(now.Add(-time.Hour)),
		}}
		w := snapshot.Build(in).Account.Windows[0]
		if w.Offer != nil {
			t.Errorf("Offer = %+v, want nil", w.Offer)
		}
	})
}
