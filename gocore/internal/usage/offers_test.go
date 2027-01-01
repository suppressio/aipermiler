package usage_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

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
