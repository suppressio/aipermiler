package usage_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/pacing/quotaperiod"
	"github.com/suppressio/aipermiler/gocore/internal/usage"
)

func offerFixture(t *testing.T) usage.Usage {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "contract", "v1", "usage-offers.json"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := usage.ParseDocument(data)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Err != nil {
		t.Fatalf("error document: %+v", doc.Err)
	}
	return doc.Usage
}

// The offers fixture carries an offer and a window of unknown period; parsing
// it and writing it back gives the same bytes (the reader understands every
// field the writer produces, #545).
func TestParseDocumentRoundTripsTheOffersFixture(t *testing.T) {
	t.Parallel()
	data, err := os.ReadFile(filepath.Join("..", "..", "contract", "v1", "usage-offers.json"))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := usage.ParseDocument(data)
	if err != nil {
		t.Fatal(err)
	}
	if doc.Err != nil {
		t.Fatalf("error document: %+v", doc.Err)
	}
	var out bytes.Buffer
	if err := usage.WriteSuccess(&out, doc.Provider, doc.Usage, doc.FetchedAt); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Bytes(), data) {
		t.Errorf("round trip:\n got %s\nwant %s", out.Bytes(), data)
	}
}

func TestOffersFixtureFields(t *testing.T) {
	t.Parallel()
	u := offerFixture(t)
	if len(u.QuotaWindows) != 3 {
		t.Fatalf("windows = %d, want 3 (the unknown-period one included)", len(u.QuotaWindows))
	}
	bonus := u.QuotaWindows[2]
	if bonus.ID != "bonus" || bonus.PeriodType != usage.PeriodBillingCycle || bonus.PeriodLength != nil || bonus.ResetsAt != nil {
		t.Errorf("unknown-period window = %+v, want billing-cycle with periodLength null", bonus)
	}
	if len(u.Offers) != 1 {
		t.Fatalf("offers = %+v", u.Offers)
	}
	o := u.Offers[0]
	if o.Label != "2x" || o.Factor != 2 || !o.UpTo || o.Source != usage.OfferProvider {
		t.Errorf("offer = %+v", o)
	}
	if len(o.Windows) != 2 || o.Windows[0] != "five-hour" || o.Windows[1] != "weekly" {
		t.Errorf("offer windows = %v", o.Windows)
	}
	if o.StartsAt == nil || !o.StartsAt.Equal(time.Date(2026, 10, 30, 21, 10, 0, 0, time.UTC)) ||
		o.EndsAt == nil || !o.EndsAt.Equal(time.Date(2026, 11, 3, 16, 0, 0, 0, time.UTC)) {
		t.Errorf("offer bounds = %v .. %v", o.StartsAt, o.EndsAt)
	}
}

// Without offers the usage document has no "offers" key at all: every existing
// fixture and store stays byte-identical (#545).
func TestUsageWithoutOffersOmitsTheKey(t *testing.T) {
	t.Parallel()
	u := usage.Usage{PlanTier: ptr("plus"), QuotaWindows: []usage.QuotaWindow{
		{ID: "w", Label: "W", PeriodType: usage.PeriodRollingDays, PeriodLength: ptr(7.0), Unit: usage.UnitPercentage, Used: 42, Total: ptr(100.0)},
	}}
	data, err := json.Marshal(u)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(data, []byte("offers")) {
		t.Errorf("usage without offers carries the key: %s", data)
	}
	want := `{"planTier":"plus","subscriptionRenewsAt":null,"quotaWindows":[{"id":"w","label":"W","periodType":"rolling-days","periodLength":7,"unit":"percentage","used":42,"total":100,"resetsAt":null}]}`
	if string(data) != want {
		t.Errorf("got  %s\nwant %s", data, want)
	}
}

// A window of unknown period declares billing-cycle with periodLength null on
// the wire: shown, never paced (the idiom budget.hasPacing already reads, #545).
func TestQuotaWindowOfUnknownPeriodMarshalsTheIdiom(t *testing.T) {
	t.Parallel()
	u := usage.Usage{QuotaWindows: []usage.QuotaWindow{{ID: "bonus", Label: "Bonus pool", PeriodType: usage.PeriodBillingCycle, Unit: usage.UnitPercentage, Used: 12}}}
	data, err := json.Marshal(u)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"planTier":null,"subscriptionRenewsAt":null,"quotaWindows":[{"id":"bonus","label":"Bonus pool","periodType":"billing-cycle","periodLength":null,"unit":"percentage","used":12,"total":null,"resetsAt":null}]}`
	if string(data) != want {
		t.Errorf("got  %s\nwant %s", data, want)
	}
}

// An offer marshals with its bounds as RFC 3339 UTC strings, null when absent.
func TestOfferMarshalJSON(t *testing.T) {
	t.Parallel()
	starts := time.Date(2026, 10, 30, 21, 10, 0, 0, time.FixedZone("CET", 3600))
	o := usage.Offer{Label: "2x", Factor: 2, UpTo: true, Windows: []string{"w"}, StartsAt: &starts, Source: usage.OfferProvider}
	data, err := json.Marshal(o)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"label":"2x","factor":2,"upTo":true,"windows":["w"],"startsAt":"2026-10-30T20:10:00Z","endsAt":null,"source":"provider"}`
	if string(data) != want {
		t.Errorf("got  %s\nwant %s", data, want)
	}
}

// FactorAt: the factor in force for a window at an instant, given the
// provider's and the manual offers (#545). A provider offer wins over a
// manual one on the same window; among several in force from the same source
// the largest factor wins; 1 when none. Start inclusive, end exclusive.
func TestFactorAt(t *testing.T) {
	t.Parallel()
	at := func(s string) time.Time {
		ts, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return ts
	}
	window := func(ids ...string) []string { return ids }
	offer := func(factor float64, windows []string, starts, ends string) usage.Offer {
		o := usage.Offer{Label: "x", Factor: factor, Windows: windows, Source: usage.OfferProvider}
		if starts != "" {
			o.StartsAt = ptr(at(starts))
		}
		if ends != "" {
			o.EndsAt = ptr(at(ends))
		}
		return o
	}
	const w = "weekly"
	cases := []struct {
		name             string
		provider, manual []usage.Offer
		windowID         string
		at               string
		want             float64
	}{
		{"none", nil, nil, w, "2026-11-01T00:00:00Z", 1},
		{"other window only", []usage.Offer{offer(2, window("five-hour"), "", "")}, nil, w, "2026-11-01T00:00:00Z", 1},
		{"no bounds", []usage.Offer{offer(2, window(w), "", "")}, nil, w, "2026-11-01T00:00:00Z", 2},
		{"before start", []usage.Offer{offer(2, window(w), "2026-11-01T12:00:00Z", "")}, nil, w, "2026-11-01T12:00:00Z", 2}, // start inclusive
		{"just before start", []usage.Offer{offer(2, window(w), "2026-11-01T12:00:00Z", "")}, nil, w, "2026-11-01T11:59:59Z", 1},
		{"at end", []usage.Offer{offer(2, window(w), "", "2026-11-03T16:00:00Z")}, nil, w, "2026-11-03T16:00:00Z", 1}, // end exclusive
		{"just before end", []usage.Offer{offer(2, window(w), "", "2026-11-03T16:00:00Z")}, nil, w, "2026-11-03T15:59:59Z", 2},
		{"inside bounds", []usage.Offer{offer(2, window(w), "2026-11-01T00:00:00Z", "2026-11-03T00:00:00Z")}, nil, w, "2026-11-02T00:00:00Z", 2},
		{"largest of the same source", []usage.Offer{offer(2, window(w), "", ""), offer(3, window(w), "", "")}, nil, w, "2026-11-01T00:00:00Z", 3},
		{"provider wins over manual", []usage.Offer{offer(2, window(w), "", "")}, []usage.Offer{offer(5, window(w), "", "")}, w, "2026-11-01T00:00:00Z", 2},
		{"manual when no provider offer is in force", nil, []usage.Offer{offer(5, window(w), "", "")}, w, "2026-11-01T00:00:00Z", 5},
		{"manual skipped on another window", nil, []usage.Offer{offer(5, window("other"), "", "")}, w, "2026-11-01T00:00:00Z", 1},
		{"provider expired, manual in force", []usage.Offer{offer(2, window(w), "", "2026-11-01T00:00:00Z")}, []usage.Offer{offer(4, window(w), "", "")}, w, "2026-11-02T00:00:00Z", 4},
		{"fractional factor", nil, []usage.Offer{offer(0.5, window(w), "", "")}, w, "2026-11-01T00:00:00Z", 0.5},
		{"overlap: the in-force one wins", []usage.Offer{offer(2, window(w), "2026-11-05T00:00:00Z", ""), offer(3, window(w), "", "2026-11-01T00:00:00Z")}, nil, w, "2026-11-02T00:00:00Z", 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := usage.FactorAt(tc.provider, tc.manual, tc.windowID, at(tc.at))
			if got != tc.want {
				t.Errorf("FactorAt = %v, want %v", got, tc.want)
			}
		})
	}
}

// FutureChanges (#546, D-3.36): the change points of the factor in force for a
// window after an instant, built on FactorAt — every offer bound after it at
// which the factor differs from the one just before. A provider offer wins over
// a manual one; "up to N" counts as N (the factor is the offer's).
func TestFutureChanges(t *testing.T) {
	t.Parallel()
	utc := time.UTC
	at := func(hour, minute int) time.Time { return time.Date(2026, 10, 20, hour, minute, 0, 0, utc) }
	start := at(8, 0)
	provider := []usage.Offer{{
		Label: "2x", Factor: 2, UpTo: true, Windows: []string{"w"}, Source: usage.OfferProvider,
		StartsAt: ptr(at(9, 0)), EndsAt: ptr(at(12, 0)),
	}}
	manual := []usage.Offer{{
		Label: "manual 3x", Factor: 3, Windows: []string{"w"}, Source: usage.OfferManual,
		StartsAt: ptr(at(10, 0)),
	}}

	t.Run("provider wins over manual on the same window", func(t *testing.T) {
		t.Parallel()
		got := usage.FutureChanges(provider, manual, "w", start)
		want := []quotaperiod.FactorChange{{At: at(9, 0), Factor: 2}, {At: at(12, 0), Factor: 3}} // at 12:00 the provider offer ended but the manual 3x is still in force
		if len(got) != len(want) {
			t.Fatalf("changes = %+v, want %+v", got, want)
		}
		for i := range want {
			if !got[i].At.Equal(want[i].At) || got[i].Factor != want[i].Factor {
				t.Errorf("change %d = %+v, want %+v", i, got[i], want[i])
			}
		}
	})
	t.Run("manual applies when the provider has none on the window", func(t *testing.T) {
		t.Parallel()
		got := usage.FutureChanges(nil, manual, "w", start)
		if len(got) != 1 || !got[0].At.Equal(at(10, 0)) || got[0].Factor != 3 {
			t.Errorf("changes = %+v, want one at 10:00 with factor 3", got)
		}
	})
	t.Run("bounds at or before from are not future changes", func(t *testing.T) {
		t.Parallel()
		if got := usage.FutureChanges(provider, nil, "w", at(9, 0)); len(got) != 1 || !got[0].At.Equal(at(12, 0)) {
			t.Errorf("changes = %+v, want only the 12:00 end", got)
		}
		if got := usage.FutureChanges(provider, nil, "w", at(12, 0)); len(got) != 0 {
			t.Errorf("changes = %+v, want none", got)
		}
	})
	t.Run("other windows and no offers", func(t *testing.T) {
		t.Parallel()
		if got := usage.FutureChanges(provider, nil, "other", start); len(got) != 0 {
			t.Errorf("changes = %+v, want none", got)
		}
		if got := usage.FutureChanges(nil, nil, "w", start); got != nil {
			t.Errorf("changes = %+v, want nil", got)
		}
	})
	t.Run("overlapping offers: the largest in force wins at each bound", func(t *testing.T) {
		t.Parallel()
		offers := []usage.Offer{
			{Label: "2x", Factor: 2, Windows: []string{"w"}, Source: usage.OfferProvider, StartsAt: ptr(at(9, 0)), EndsAt: ptr(at(11, 0))},
			{Label: "3x", Factor: 3, Windows: []string{"w"}, Source: usage.OfferProvider, StartsAt: ptr(at(10, 0)), EndsAt: ptr(at(12, 0))},
		}
		got := usage.FutureChanges(offers, nil, "w", start)
		want := []quotaperiod.FactorChange{{At: at(9, 0), Factor: 2}, {At: at(10, 0), Factor: 3}, {At: at(12, 0), Factor: 1}} // at 11:00 the 2x ends but the 3x is still in force: no change
		if len(got) != len(want) {
			t.Fatalf("changes = %+v, want %+v", got, want)
		}
		for i := range want {
			if !got[i].At.Equal(want[i].At) || got[i].Factor != want[i].Factor {
				t.Errorf("change %d = %+v, want %+v", i, got[i], want[i])
			}
		}
	})
}

// OfferAt (#548) is the one choice of the offer in force for a window at an
// instant: provider over manual, then the largest factor, on a tie the one
// that ends last (no end last of all); nil when none is in force. FactorAt is
// its factor, so the two never disagree.
func TestOfferAt(t *testing.T) {
	t.Parallel()
	at := func(s string) time.Time {
		ts, err := time.Parse(time.RFC3339, s)
		if err != nil {
			t.Fatal(err)
		}
		return ts
	}
	p := func(factor float64, ends string) usage.Offer {
		o := usage.Offer{Label: "p", Factor: factor, Windows: []string{"w"}, Source: usage.OfferProvider}
		if ends != "" {
			o.EndsAt = ptr(at(ends))
		}
		return o
	}
	m := func(factor float64, ends string) usage.Offer {
		o := usage.Offer{Label: "m", Factor: factor, Windows: []string{"w"}, Source: usage.OfferManual}
		if ends != "" {
			o.EndsAt = ptr(at(ends))
		}
		return o
	}
	const now = "2026-11-04T15:00:00Z"
	cases := []struct {
		name             string
		provider, manual []usage.Offer
		wantLabel        string // "" = nil
		wantFactor       float64
	}{
		{"none", nil, nil, "", 1},
		{"other window only", []usage.Offer{{Label: "p", Factor: 2, Windows: []string{"other"}, Source: usage.OfferProvider}}, nil, "", 1},
		{"just ended is not in force", []usage.Offer{{Label: "p", Factor: 2, Windows: []string{"w"}, Source: usage.OfferProvider, EndsAt: ptr(at(now))}}, nil, "", 1}, // end exclusive
		{"provider offer", []usage.Offer{p(2, "")}, nil, "p", 2},
		{"provider wins over a larger manual one", []usage.Offer{p(2, "")}, []usage.Offer{m(5, "")}, "p", 2},
		{"manual when the provider has none in force", nil, []usage.Offer{m(5, "")}, "m", 5},
		{"largest factor of the source", []usage.Offer{p(2, ""), p(3, "")}, nil, "p", 3},
		{"tie: the one that ends last", []usage.Offer{p(2, "2026-11-10T00:00:00Z"), p(2, "2026-11-20T00:00:00Z")}, nil, "p", 2},
		{"tie: no end is last of all", []usage.Offer{p(2, "2026-12-01T00:00:00Z"), p(2, "")}, nil, "p", 2},
		{"non-positive factor is a provider bug, not an offer", []usage.Offer{p(0, ""), p(-3, "")}, []usage.Offer{m(2, "")}, "m", 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := usage.OfferAt(tc.provider, tc.manual, "w", at(now))
			if tc.wantLabel == "" {
				if got != nil {
					t.Errorf("OfferAt = %+v, want nil", got)
				}
				if f := usage.FactorAt(tc.provider, tc.manual, "w", at(now)); f != 1 {
					t.Errorf("FactorAt = %v, want 1", f)
				}
				return
			}
			if got == nil || got.Label != tc.wantLabel || got.Factor != tc.wantFactor {
				t.Fatalf("OfferAt = %+v, want label %q factor %v", got, tc.wantLabel, tc.wantFactor)
			}
			// On a tie the chosen offer is the one that ends last: distinguish
			// the two 2x offers by their end.
			if tc.name == "tie: the one that ends last" && (got.EndsAt == nil || !got.EndsAt.Equal(at("2026-11-20T00:00:00Z"))) {
				t.Errorf("tie: chose endsAt %v, want 2026-11-20", got.EndsAt)
			}
			if tc.name == "tie: no end is last of all" && got.EndsAt != nil {
				t.Errorf("tie: chose endsAt %v, want nil", got.EndsAt)
			}
			if f, want := usage.FactorAt(tc.provider, tc.manual, "w", at(now)), got.Factor; f != want {
				t.Errorf("FactorAt = %v, want the chosen offer's %v", f, want)
			}
		})
	}
}
