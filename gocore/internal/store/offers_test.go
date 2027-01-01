package store_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/store"
	"github.com/suppressio/aipermiler/gocore/internal/usage"
)

// Manual offers on an account and the offers of the last read persist and
// reopen; without them the file has no "offers" key and the history no
// "work"/"factor", so a store written before #545 is rewritten unchanged (#545).
func TestOffersPersistAndStayAbsentWithoutThem(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := mustOpen(t, dir)
	seven, hundred := 7.0, 100.0
	starts := time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)
	ends := time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)
	err := s.Update(func(st *store.State) error {
		st.Accounts = []store.Account{{
			ID: "a1", Provider: "codex", Label: "A", Enabled: true, Schedule: store.Schedule{HoursPerDay: 8},
			Offers: []usage.Offer{{Label: "2x", Factor: 2, UpTo: true, Windows: []string{"codex-7d"}, StartsAt: &starts, EndsAt: &ends, Source: usage.OfferManual}},
		}}
		a := st.Account("a1")
		a.Record("codex-7d", sample(0, 12.5), day, historySettings())
		a.LastGood = &store.LastGood{
			UpdatedAt:    day,
			QuotaWindows: []store.Window{{ID: "codex-7d", Label: "7-day", PeriodType: usage.PeriodRollingDays, PeriodLength: &seven, Unit: usage.UnitPercentage, Used: 12.5, Total: &hundred}},
			Offers:       []usage.Offer{{Label: "2x", Factor: 2, Windows: []string{"codex-7d"}, Source: usage.OfferProvider}},
		}
		return nil
	})
	if err != nil {
		t.Fatalf("Update: %v", err)
	}
	data, err := os.ReadFile(filepath.Join(dir, store.FileName))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"offers"`) {
		t.Errorf("the file lacks the offers:\n%s", data)
	}
	reopened := mustOpen(t, dir).Snapshot()
	account := reopened.Account("a1")
	// The history of a read without an offer in force has no work and no factor.
	hist := account.History["codex-7d"]
	if len(hist.DailyUsage) != 1 || hist.DailyUsage[0].Work != nil ||
		len(hist.RecentSamples) != 1 || hist.RecentSamples[0].Factor != nil {
		t.Errorf("history = %+v; want no work and no factor", hist)
	}
	if account == nil || len(account.Offers) != 1 || account.Offers[0].Source != usage.OfferManual || account.Offers[0].Factor != 2 {
		t.Fatalf("account offers = %+v", account)
	}
	if account.LastGood == nil || len(account.LastGood.Offers) != 1 || account.LastGood.Offers[0].Source != usage.OfferProvider {
		t.Fatalf("lastGood offers = %+v", account.LastGood)
	}
	// The last good read converts back to a usage document with its offers.
	u := account.LastGood.Usage()
	if len(u.Offers) != 1 || u.Offers[0].Label != "2x" || u.QuotaWindows[0].PeriodType != usage.PeriodRollingDays {
		t.Errorf("lastGood usage = %+v", u)
	}

	// A store without offers rewrites without the new keys.
	dir2 := t.TempDir()
	s2 := mustOpen(t, dir2)
	if err := s2.Update(func(st *store.State) error {
		st.Accounts = []store.Account{{ID: "b", Provider: "claude", Enabled: true, Schedule: store.Schedule{HoursPerDay: 8}}}
		st.Account("b").Record("claude-7d", sample(0, 30), day, historySettings())
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	data2, err := os.ReadFile(filepath.Join(dir2, store.FileName))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"offers"`, `"work"`, `"factor"`} {
		if strings.Contains(string(data2), key) {
			t.Errorf("a store without offers carries %s:\n%s", key, data2)
		}
	}
}

// A store.json written before #545 (no offers, no work) opens unchanged and is
// rewritten without the new fields while there are no offers.
func TestPreOffersStoreLoadsAndRewritesUnchanged(t *testing.T) {
	t.Parallel()
	old := `{"schemaVersion":1,"settings":{"refreshIntervalMinutes":30,"retentionDays":90,"notificationThresholdPercent":80,"notifications":"all"},"accounts":[{"id":"a","provider":"claude","label":"A","enabled":true,"renewalDay":0,"schedule":{"enabled":false,"days":[1,1,1,1,1,1,1],"hoursPerDay":8},"history":{"claude-7d":{"dailyUsage":[{"day":"2026-03-10T00:00:00Z","used":30,"dayStartUsed":12.5}],"recentSamples":[{"at":"2026-03-10T09:00:00Z","used":30}]}},"lastGood":{"updatedAt":"2026-03-10T09:00:00Z","planTier":null,"subscriptionRenewsAt":null,"quotaWindows":[{"id":"claude-7d","label":"7-day limit","periodType":"rolling-days","periodLength":7,"unit":"percentage","used":30,"total":100,"resetsAt":"2026-03-17T09:00:00Z"}]}}]}` + "\n"
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, store.FileName), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	s := mustOpen(t, dir)
	if err := s.Update(func(st *store.State) error { st.Settings.RetentionDays = 60; return nil }); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(dir, store.FileName))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	blob := string(data)
	for _, key := range []string{`"offers"`, `"work"`, `"factor"`} {
		if strings.Contains(blob, key) {
			t.Errorf("the rewritten store carries %s:\n%s", key, blob)
		}
	}
	// The old fields are all still there.
	account := doc["accounts"].([]any)[0].(map[string]any) //nolint:forcetypeassert // written above
	if account["history"] == nil || account["lastGood"] == nil {
		t.Errorf("history or lastGood lost:\n%s", blob)
	}
}
