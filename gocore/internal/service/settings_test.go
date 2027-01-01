package service_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/pacing/history"
	"github.com/suppressio/aipermiler/gocore/internal/store"
	"github.com/suppressio/aipermiler/gocore/internal/usage"
)

func strPtr(s string) *string { return &s }

// fixtureState is the store state the settings fixture describes, with a
// history and a last good read the document must not show.
func fixtureState(t *testing.T) (store.Settings, []store.Account) {
	t.Helper()
	every := [7]float64{1, 1, 1, 1, 1, 1, 1}
	return store.Settings{RefreshIntervalMinutes: 15, RetentionDays: 90, NotificationThresholdPercent: 80, Notifications: store.NotificationsAll},
		[]store.Account{
			{
				ID: "claude", Provider: "claude", Label: "Work", Enabled: true,
				Schedule:      store.Schedule{Enabled: true, Days: [7]float64{0, 1, 1, 1, 1, 0.5, 0}, HoursPerDay: 8},
				BinaryPath:    strPtr("/opt/claude/bin/claude"),
				LocalInsights: true,
				History:       map[string]history.State{"five-hour": {}},
				LastGood:      lastGood(t, "usage-ok"),
			},
			{
				ID: "copilot-1a2b3c4d", Provider: "copilot", Label: "Company", RenewalDay: 15,
				Schedule: store.Schedule{Days: every, HoursPerDay: 7.5}, Host: "acme.ghe.com", Scope: "organization",
				AuthMethod: "oauth",
			},
			{
				ID: "copilot", Provider: "copilot", Enabled: true, RenewalDay: 1,
				Schedule: store.Schedule{Days: every, HoursPerDay: 8}, Scope: "personal", ManualQuota: 300,
				AuthMethod: "pat",
			},
			{
				ID: "codex", Provider: "codex", Label: "Codex", Enabled: true, Schedule: store.Schedule{Days: every, HoursPerDay: 8},
				Offers: []usage.Offer{{
					Label: "Weekend 2x", Factor: 2, Windows: []string{"codex-7d"}, Source: usage.OfferManual,
					StartsAt: ptrTime(time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)),
					EndsAt:   ptrTime(time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)),
				}},
			},
		}
}

func ptrTime(t time.Time) *time.Time { return &t }

func newSettingsAPI(t *testing.T, settings store.Settings, accounts ...store.Account) *apiFixture {
	t.Helper()
	api := newAPI(t, accounts...)
	if err := api.st.Update(func(s *store.State) error { s.Settings = settings; return nil }); err != nil {
		t.Fatal(err)
	}
	return api
}

// GET /api/v1/settings is the settings and the accounts' settings, never the
// history, the last good read or a secret (fixture contract/v1/service/settings.json).
func TestGetSettingsServesTheFixture(t *testing.T) {
	t.Parallel()
	settings, accounts := fixtureState(t)
	api := newSettingsAPI(t, settings, accounts...)
	w := api.do(t, http.MethodGet, "/api/v1/settings", "")
	if want := string(fixture(t, "service/settings")); w.Code != http.StatusOK || w.Body.String() != want {
		t.Errorf("status %d body\n%s\nwant\n%s", w.Code, w.Body, want)
	}
	if ct := w.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("Content-Type = %q", ct)
	}
}

// PUT /api/v1/settings replaces the settings and the account list, keeps each
// remaining account's history and last good read, and answers the new document.
func TestPutSettingsReplacesAndKeepsHistory(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the fixture's binaryPath is a Unix absolute path")
	}
	settings, accounts := fixtureState(t)
	old := accounts[0]
	old.Label, old.BinaryPath = "Old", nil
	gone := store.Account{ID: "gone", Provider: "codex", Enabled: true, Schedule: store.Schedule{HoursPerDay: 8}}
	api := newSettingsAPI(t, store.Empty().Settings, old, gone)
	w := api.do(t, http.MethodPut, "/api/v1/settings", string(fixture(t, "service/settings")))
	if want := string(fixture(t, "service/settings")); w.Code != http.StatusOK || w.Body.String() != want {
		t.Fatalf("status %d body\n%s\nwant\n%s", w.Code, w.Body, want)
	}
	snap := api.st.Snapshot()
	if snap.Settings != settings {
		t.Errorf("settings = %+v; want %+v", snap.Settings, settings)
	}
	if len(snap.Accounts) != len(accounts) || snap.Account("gone") != nil {
		t.Fatalf("accounts = %+v", snap.Accounts)
	}
	kept := snap.Account("claude")
	if kept.Label != "Work" || kept.LastGood == nil || !reflect.DeepEqual(kept.History, old.History) {
		t.Errorf("claude = %+v; want the new label with its history and last good read", kept)
	}
	if added := snap.Account("codex"); added.LastGood != nil || len(added.History) != 0 {
		t.Errorf("an added account came with data: %+v", added)
	}
}

// The loop is told about added, removed, enabled, disabled accounts and those
// whose reads change; not about a label, schedule, renewal day, local insights
// or Copilot authentication method (#284, #336).
func TestPutSettingsTellsTheLoopWhichAccountsChanged(t *testing.T) {
	t.Parallel()
	schedule := store.Schedule{Days: [7]float64{1, 1, 1, 1, 1, 1, 1}, HoursPerDay: 8}
	acc := func(id, provider string, enabled bool) store.Account {
		return store.Account{ID: id, Provider: provider, Label: id, Enabled: enabled, Schedule: schedule}
	}
	cop := acc("cop", "copilot", true)
	cop.Host = "acme.ghe.com"
	api := newSettingsAPI(t, store.Empty().Settings,
		cop, acc("label", "claude", true), acc("off", "claude", false), acc("bin", "codex", true),
		acc("gone", "codex", true), acc("same", "codex", true), acc("disable", "codex", true))
	bin := filepath.Join(t.TempDir(), "codex")
	body := `{"schemaVersion":1,"settings":{"refreshIntervalMinutes":60,"retentionDays":30,"notificationThresholdPercent":90},"accounts":[` +
		`{"id":"cop","provider":"copilot","label":"cop","enabled":true,"renewalDay":0,"schedule":{"enabled":false,"days":[1,1,1,1,1,1,1],"hoursPerDay":8},"host":"https://API.Acme.ghe.com/","authMethod":"oauth"},` +
		`{"id":"label","provider":"claude","label":"New","enabled":true,"renewalDay":12,"schedule":{"enabled":true,"days":[0,1,1,1,1,1,0],"hoursPerDay":6},"localInsights":true},` +
		`{"id":"off","provider":"claude","label":"off","enabled":true,"renewalDay":0,"schedule":{"enabled":false,"days":[1,1,1,1,1,1,1],"hoursPerDay":8}},` +
		`{"id":"bin","provider":"codex","label":"bin","enabled":true,"renewalDay":0,"schedule":{"enabled":false,"days":[1,1,1,1,1,1,1],"hoursPerDay":8},"binaryPath":` + jsonString(bin) + `},` +
		`{"id":"same","provider":"codex","label":"same","enabled":true,"renewalDay":0,"schedule":{"enabled":false,"days":[1,1,1,1,1,1,1],"hoursPerDay":8}},` +
		`{"id":"disable","provider":"codex","label":"disable","enabled":false,"renewalDay":0,"schedule":{"enabled":false,"days":[1,1,1,1,1,1,1],"hoursPerDay":8}},` +
		`{"id":"new","provider":"codex","label":"new","enabled":true,"renewalDay":0,"schedule":{"enabled":false,"days":[1,1,1,1,1,1,1],"hoursPerDay":8}}]}`
	w := api.do(t, http.MethodPut, "/api/v1/settings", body)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d body %s", w.Code, w.Body)
	}
	want := [][]string{{"bin", "disable", "gone", "new", "off"}}
	if !reflect.DeepEqual(api.loop.changed, want) {
		t.Errorf("Changed = %v; want %v", api.loop.changed, want)
	}
	if got := api.st.Snapshot().Account("cop").Host; got != "acme.ghe.com" {
		t.Errorf("host stored as %q; want the normalized acme.ghe.com", got)
	}
	if snap := api.st.Snapshot(); snap.Account("cop").AuthMethod != "oauth" || !snap.Account("label").LocalInsights {
		t.Errorf("authMethod %q, localInsights %v; want oauth and true stored", snap.Account("cop").AuthMethod, snap.Account("label").LocalInsights)
	}
	// The same document again changes nothing: the loop is not told.
	api.loop.changed = nil
	if w := api.do(t, http.MethodPut, "/api/v1/settings", body); w.Code != http.StatusOK || api.loop.changed != nil {
		t.Errorf("status %d, Changed = %v; want 200 and no call", w.Code, api.loop.changed)
	}
}

// A GLM account is a plain account (#390): no provider field of its own, read
// by its id alone, and like any other it cannot change provider.
func TestPutSettingsAcceptsAGlmAccount(t *testing.T) {
	t.Parallel()
	api := newSettingsAPI(t, store.Empty().Settings, copilotAccount("z1"))
	schedule := `"schedule":{"enabled":false,"days":[1,1,1,1,1,1,1],"hoursPerDay":8}`
	glmAccount := `{"id":"z2","provider":"glm","label":"Z.ai","enabled":false,"renewalDay":0,` + schedule + `}`
	// z1 exists as a Copilot account: it cannot become a glm one.
	rebound := `{"schemaVersion":1,"settings":{"refreshIntervalMinutes":30,"retentionDays":90,"notificationThresholdPercent":80},"accounts":[` +
		`{"id":"z1","provider":"glm","label":"z1","enabled":true,"renewalDay":0,` + schedule + `}]}`
	w := api.do(t, http.MethodPut, "/api/v1/settings", rebound)
	if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), `"message":"accounts[0].provider: `) {
		t.Fatalf("a Copilot account became a glm one: status %d body %s", w.Code, w.Body)
	}
	body := `{"schemaVersion":1,"settings":{"refreshIntervalMinutes":30,"retentionDays":90,"notificationThresholdPercent":80},"accounts":[` +
		`{"id":"z1","provider":"copilot","label":"z1","enabled":true,"renewalDay":0,` + schedule + `,"host":"github.com"},` + glmAccount + `]}`
	w = api.do(t, http.MethodPut, "/api/v1/settings", body)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d body %s", w.Code, w.Body)
	}
	account := api.st.Snapshot().Account("z2")
	if account == nil || account.Provider != "glm" || account.Host != "" || account.Enabled || account.Scope != "" || account.Schedule.HoursPerDay != 8 {
		t.Fatalf("z2 stored as %+v", account)
	}
	if got := accountOf(decode(t, w.Body.Bytes()), 1); got["provider"] != "glm" || got["host"] != nil {
		t.Errorf("GET document: %s", w.Body)
	}
	if !reflect.DeepEqual(api.loop.changed, [][]string{{"z1", "z2"}}) {
		t.Errorf("Changed = %v", api.loop.changed)
	}
}

// A Mistral account is a plain keyring account: no Copilot-only field is accepted.
func TestPutSettingsAcceptsAMistralAccount(t *testing.T) {
	t.Parallel()
	api := newSettingsAPI(t, store.Empty().Settings)
	schedule := `"schedule":{"enabled":false,"days":[1,1,1,1,1,1,1],"hoursPerDay":8}`
	body := `{"schemaVersion":1,"settings":{"refreshIntervalMinutes":30,"retentionDays":90,"notificationThresholdPercent":80},"accounts":[` +
		`{"id":"m1","provider":"mistral","label":"Mistral","enabled":true,"renewalDay":0,` + schedule + `}]}`
	w := api.do(t, http.MethodPut, "/api/v1/settings", body)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d body %s", w.Code, w.Body)
	}
	account := api.st.Snapshot().Account("m1")
	if account == nil || account.Provider != "mistral" || account.Host != "" || account.Scope != "" || !account.Enabled {
		t.Fatalf("m1 stored as %+v", account)
	}
	if got := accountOf(decode(t, w.Body.Bytes()), 0); got["provider"] != "mistral" || got["host"] != nil {
		t.Errorf("GET document: %s", w.Body)
	}
}

func decode(t *testing.T, body []byte) map[string]any {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(body, &doc); err != nil {
		t.Fatalf("not a document: %s", body)
	}
	return doc
}

func jsonString(s string) string {
	data, _ := json.Marshal(s)
	return string(data)
}

// validAccount is one valid account object of a settings document.
func validAccount() map[string]any {
	return map[string]any{
		"id": "a", "provider": "copilot", "label": "A", "enabled": true, "renewalDay": 0,
		"schedule": map[string]any{"enabled": false, "days": []any{1, 1, 1, 1, 1, 1, 1}, "hoursPerDay": 8},
	}
}

// validOffer is a manual offer the settings validation accepts (#545).
func validOffer() map[string]any {
	return map[string]any{
		"label": "2x", "factor": 2, "upTo": true, "windows": []any{"w"},
		"startsAt": "2026-10-31T00:00:00Z", "endsAt": "2026-11-30T00:00:00Z", "source": "manual",
	}
}

// The label limit counts characters (runes), not bytes: a 60-character label
// with accents and emoji is accepted (#545 review).
func TestPutSettingsOfferLabelCountsRunes(t *testing.T) {
	t.Parallel()
	api := newSettingsAPI(t, store.Empty().Settings)
	label := strings.Repeat("à", 20) + strings.Repeat("🎉", 20) + strings.Repeat("x", 20) // 60 runes, 140 bytes
	if got := len(label); got != 140 {
		t.Fatalf("test label is %d bytes, want 140", got)
	}
	doc := validDocument()
	offer := validOffer()
	offer["label"] = label
	accountOf(doc, 0)["offers"] = []any{offer}
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	w := api.do(t, http.MethodPut, "/api/v1/settings", string(data))
	if w.Code != http.StatusOK {
		t.Fatalf("a 60-rune label was refused: status %d body %s", w.Code, w.Body)
	}
	if got := api.st.Snapshot().Account("a").Offers[0].Label; got != label {
		t.Errorf("label stored as %q, want %q", got, label)
	}
	if got := accountOf(decode(t, w.Body.Bytes()), 0)["offers"].([]any)[0].(map[string]any)["label"]; got != label { //nolint:forcetypeassert // built above
		t.Errorf("label served as %v", got)
	}
}

// A manual offer is accepted, stored as manual and served back (#545): the
// round trip through GET/PUT keeps it, and an account that keeps its history
// keeps its offers only when the document sends them.
func TestPutSettingsAcceptsManualOffers(t *testing.T) {
	t.Parallel()
	api := newSettingsAPI(t, store.Empty().Settings, store.Account{ID: "existing", Provider: "codex", Enabled: true, Schedule: store.Schedule{HoursPerDay: 8}})
	doc := validDocument()
	accountOf(doc, 1)["id"] = "existing"
	accountOf(doc, 1)["provider"] = "codex"
	accountOf(doc, 1)["offers"] = []any{validOffer()}
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	w := api.do(t, http.MethodPut, "/api/v1/settings", string(data))
	if w.Code != http.StatusOK {
		t.Fatalf("status %d body %s", w.Code, w.Body)
	}
	account := api.st.Snapshot().Account("existing")
	if account == nil || len(account.Offers) != 1 {
		t.Fatalf("offers stored as %+v", account)
	}
	offer := account.Offers[0]
	if offer.Source != usage.OfferManual || offer.Factor != 2 || !offer.UpTo || offer.Label != "2x" ||
		len(offer.Windows) != 1 || offer.Windows[0] != "w" ||
		offer.StartsAt == nil || !offer.StartsAt.Equal(time.Date(2026, 10, 31, 0, 0, 0, 0, time.UTC)) ||
		offer.EndsAt == nil || !offer.EndsAt.Equal(time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("offer = %+v", offer)
	}
	got := accountOf(decode(t, w.Body.Bytes()), 1)
	if offers, ok := got["offers"].([]any); !ok || len(offers) != 1 {
		t.Fatalf("answer lacks the offers: %s", w.Body)
	}
	// A later PUT without offers replaces them: the document is written whole.
	doc2 := validDocument()
	accountOf(doc2, 1)["id"], accountOf(doc2, 1)["provider"] = "existing", "codex"
	data2, _ := json.Marshal(doc2)
	w2 := api.do(t, http.MethodPut, "/api/v1/settings", string(data2))
	if w2.Code != http.StatusOK {
		t.Fatalf("status %d body %s", w2.Code, w2.Body)
	}
	if got := api.st.Snapshot().Account("existing"); len(got.Offers) != 0 {
		t.Errorf("offers = %+v; want none after a document without them", got.Offers)
	}
}

func validDocument() map[string]any {
	return map[string]any{
		"schemaVersion": 1,
		"settings":      map[string]any{"refreshIntervalMinutes": 30, "retentionDays": 90, "notificationThresholdPercent": 80},
		"accounts":      []any{validAccount(), map[string]any{"id": "c", "provider": "claude", "label": "C", "enabled": true, "renewalDay": 0, "schedule": map[string]any{"enabled": false, "days": []any{1, 1, 1, 1, 1, 1, 1}, "hoursPerDay": 8}}},
	}
}

func settingsOf(doc map[string]any) map[string]any {
	return doc["settings"].(map[string]any) //nolint:forcetypeassert // built above
}

func accountOf(doc map[string]any, i int) map[string]any {
	return doc["accounts"].([]any)[i].(map[string]any) //nolint:forcetypeassert // built above
}

// Invalid input is a 400 usage error with reason invalid_settings, whose
// message starts with the field; nothing is written and the loop is not told.
func TestPutSettingsRejectsInvalidInput(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name   string
		body   string                   // used when set
		change func(doc map[string]any) // applied to a valid document
		field  string                   // the message's prefix
	}{
		{name: "not JSON", body: "{", field: "body"},
		{name: "two objects", body: "{} {}", field: "body"},
		{name: "empty body", body: " ", field: "body"},
		{name: "newer schema", change: func(d map[string]any) { d["schemaVersion"] = 2 }, field: "schemaVersion"},
		{name: "no settings", change: func(d map[string]any) { delete(d, "settings") }, field: "settings"},
		{name: "no accounts", change: func(d map[string]any) { delete(d, "accounts") }, field: "accounts"},
		{name: "interval too short", change: func(d map[string]any) { settingsOf(d)["refreshIntervalMinutes"] = 4 }, field: "settings.refreshIntervalMinutes"},
		{name: "interval too long", change: func(d map[string]any) { settingsOf(d)["refreshIntervalMinutes"] = 1441 }, field: "settings.refreshIntervalMinutes"},
		{name: "interval of the wrong type", change: func(d map[string]any) { settingsOf(d)["refreshIntervalMinutes"] = "30" }, field: "settings.refreshIntervalMinutes"},
		{name: "interval not an integer", change: func(d map[string]any) { settingsOf(d)["refreshIntervalMinutes"] = 7.5 }, field: "settings.refreshIntervalMinutes"},
		{name: "account renewalDay of the wrong type", change: func(d map[string]any) { accountOf(d, 0)["renewalDay"] = "1" }, field: "accounts[0].renewalDay"},
		{name: "account enabled of the wrong type", change: func(d map[string]any) { accountOf(d, 1)["enabled"] = "yes" }, field: "accounts[1].enabled"},
		{name: "account label of the wrong type", change: func(d map[string]any) { accountOf(d, 0)["label"] = 42 }, field: "accounts[0].label"},
		{name: "account schedule.days of the wrong type", change: func(d map[string]any) {
			accountOf(d, 0)["schedule"].(map[string]any)["days"] = "1,1,1,1,1,1,1" //nolint:forcetypeassert // built above
		}, field: "accounts[0].schedule.days"},
		{name: "no retention", change: func(d map[string]any) { settingsOf(d)["retentionDays"] = 0 }, field: "settings.retentionDays"},
		{name: "threshold 0", change: func(d map[string]any) { settingsOf(d)["notificationThresholdPercent"] = 0 }, field: "settings.notificationThresholdPercent"},
		{name: "unknown notification level", change: func(d map[string]any) { settingsOf(d)["notifications"] = "some" }, field: "settings.notifications"},
		{name: "threshold over 100", change: func(d map[string]any) { settingsOf(d)["notificationThresholdPercent"] = 101 }, field: "settings.notificationThresholdPercent"},
		{name: "empty id", change: func(d map[string]any) { accountOf(d, 0)["id"] = "" }, field: "accounts[0].id"},
		{name: "id with a slash", change: func(d map[string]any) { accountOf(d, 0)["id"] = "a/b" }, field: "accounts[0].id"},
		{name: "duplicate id", change: func(d map[string]any) { accountOf(d, 1)["id"] = "a"; accountOf(d, 1)["provider"] = "copilot" }, field: "accounts[1].id"},
		{name: "unknown provider", change: func(d map[string]any) { accountOf(d, 0)["provider"] = "nope" }, field: "accounts[0].provider"},
		{name: "provider of an existing account", change: func(d map[string]any) { accountOf(d, 0)["id"] = "existing" }, field: "accounts[0].provider"},
		{name: "renewal day 32", change: func(d map[string]any) { accountOf(d, 1)["renewalDay"] = 32 }, field: "accounts[1].renewalDay"},
		{name: "negative renewal day", change: func(d map[string]any) { accountOf(d, 0)["renewalDay"] = -1 }, field: "accounts[0].renewalDay"},
		{name: "six days", change: func(d map[string]any) {
			accountOf(d, 0)["schedule"].(map[string]any)["days"] = []any{1, 1, 1, 1, 1, 1} //nolint:forcetypeassert // built above
		}, field: "accounts[0].schedule.days"},
		{name: "day weight 0.3", change: func(d map[string]any) {
			accountOf(d, 0)["schedule"].(map[string]any)["days"] = []any{1, 1, 0.3, 1, 1, 1, 1} //nolint:forcetypeassert // built above
		}, field: "accounts[0].schedule.days"},
		{name: "no hours", change: func(d map[string]any) {
			accountOf(d, 0)["schedule"].(map[string]any)["hoursPerDay"] = 0 //nolint:forcetypeassert // built above
		}, field: "accounts[0].schedule.hoursPerDay"},
		{name: "25 hours", change: func(d map[string]any) {
			accountOf(d, 0)["schedule"].(map[string]any)["hoursPerDay"] = 25 //nolint:forcetypeassert // built above
		}, field: "accounts[0].schedule.hoursPerDay"},
		{name: "foreign host", change: func(d map[string]any) { accountOf(d, 0)["host"] = "evil.example.com" }, field: "accounts[0].host"},
		{name: "host on claude", change: func(d map[string]any) { accountOf(d, 1)["host"] = "github.com" }, field: "accounts[1].host"},
		{name: "unknown scope", change: func(d map[string]any) { accountOf(d, 0)["scope"] = "team" }, field: "accounts[0].scope"},
		{name: "negative quota", change: func(d map[string]any) { accountOf(d, 0)["manualQuota"] = -1 }, field: "accounts[0].manualQuota"},
		{name: "relative binary", change: func(d map[string]any) { accountOf(d, 1)["binaryPath"] = "bin/claude" }, field: "accounts[1].binaryPath"},
		{name: "local insights on copilot", change: func(d map[string]any) { accountOf(d, 0)["localInsights"] = true }, field: "accounts[0].localInsights"},
		{name: "local insights on two claude accounts", change: func(d map[string]any) {
			second := validAccount()
			second["id"], second["provider"], second["localInsights"] = "c2", "claude", true
			accountOf(d, 1)["localInsights"] = true
			d["accounts"] = append(d["accounts"].([]any), second) //nolint:forcetypeassert // built above
		}, field: "accounts[2].localInsights"},
		{name: "unknown auth method", change: func(d map[string]any) { accountOf(d, 0)["authMethod"] = "password" }, field: "accounts[0].authMethod"},
		{name: "auth method on claude", change: func(d map[string]any) { accountOf(d, 1)["authMethod"] = "pat" }, field: "accounts[1].authMethod"},
		{name: "binary on copilot", change: func(d map[string]any) { accountOf(d, 0)["binaryPath"] = filepath.Join(t.TempDir(), "x") }, field: "accounts[0].binaryPath"},
		{name: "host on glm", change: func(d map[string]any) { accountOf(d, 0)["provider"] = "glm"; accountOf(d, 0)["host"] = "github.com" }, field: "accounts[0].host"},
		{name: "auth method on glm", change: func(d map[string]any) { accountOf(d, 0)["provider"] = "glm"; accountOf(d, 0)["authMethod"] = "pat" }, field: "accounts[0].authMethod"},
		{name: "binary on glm", change: func(d map[string]any) {
			accountOf(d, 0)["provider"] = "glm"
			accountOf(d, 0)["binaryPath"] = filepath.Join(t.TempDir(), "x")
		}, field: "accounts[0].binaryPath"},
		{name: "offers not an array", change: func(d map[string]any) { accountOf(d, 0)["offers"] = map[string]any{} }, field: "accounts[0].offers"},
		{name: "offer not an object", change: func(d map[string]any) { accountOf(d, 0)["offers"] = []any{5} }, field: "accounts[0].offers[0]"},
		{name: "offer factor of the wrong type", change: func(d map[string]any) {
			accountOf(d, 0)["offers"] = []any{map[string]any{"label": "2x", "factor": "2", "upTo": false, "windows": []any{"w"}, "source": "manual"}}
		}, field: "accounts[0].offers[0].factor"},
		{name: "offer factor 0", change: func(d map[string]any) {
			accountOf(d, 0)["offers"] = []any{validOffer()}
			accountOf(d, 0)["offers"].([]any)[0].(map[string]any)["factor"] = 0 //nolint:forcetypeassert // built above
		}, field: "accounts[0].offers[0].factor"},
		{name: "offer factor over 100", change: func(d map[string]any) {
			accountOf(d, 0)["offers"] = []any{validOffer()}
			accountOf(d, 0)["offers"].([]any)[0].(map[string]any)["factor"] = 101 //nolint:forcetypeassert // built above
		}, field: "accounts[0].offers[0].factor"},
		{name: "offer label empty", change: func(d map[string]any) {
			accountOf(d, 0)["offers"] = []any{validOffer()}
			accountOf(d, 0)["offers"].([]any)[0].(map[string]any)["label"] = "  " //nolint:forcetypeassert // built above
		}, field: "accounts[0].offers[0].label"},
		{name: "offer label too long", change: func(d map[string]any) {
			accountOf(d, 0)["offers"] = []any{validOffer()}
			accountOf(d, 0)["offers"].([]any)[0].(map[string]any)["label"] = strings.Repeat("x", 61) //nolint:forcetypeassert // built above
		}, field: "accounts[0].offers[0].label"},
		{name: "offer label of 61 runes in multibyte characters", change: func(d map[string]any) {
			accountOf(d, 0)["offers"] = []any{validOffer()}
			accountOf(d, 0)["offers"].([]any)[0].(map[string]any)["label"] = strings.Repeat("🎉", 61) //nolint:forcetypeassert // built above
		}, field: "accounts[0].offers[0].label"},
		{name: "offer without windows", change: func(d map[string]any) {
			accountOf(d, 0)["offers"] = []any{validOffer()}
			accountOf(d, 0)["offers"].([]any)[0].(map[string]any)["windows"] = []any{} //nolint:forcetypeassert // built above
		}, field: "accounts[0].offers[0].windows"},
		{name: "offer with an empty window id", change: func(d map[string]any) {
			accountOf(d, 0)["offers"] = []any{validOffer()}
			accountOf(d, 0)["offers"].([]any)[0].(map[string]any)["windows"] = []any{""} //nolint:forcetypeassert // built above
		}, field: "accounts[0].offers[0].windows"},
		{name: "offer ending before it starts", change: func(d map[string]any) {
			accountOf(d, 0)["offers"] = []any{validOffer()}
			o := accountOf(d, 0)["offers"].([]any)[0].(map[string]any) //nolint:forcetypeassert // built above
			o["startsAt"], o["endsAt"] = "2026-11-30T00:00:00Z", "2026-10-31T00:00:00Z"
		}, field: "accounts[0].offers[0].endsAt"},
		{name: "offer with the same start and end", change: func(d map[string]any) {
			accountOf(d, 0)["offers"] = []any{validOffer()}
			o := accountOf(d, 0)["offers"].([]any)[0].(map[string]any) //nolint:forcetypeassert // built above
			o["endsAt"] = o["startsAt"]
		}, field: "accounts[0].offers[0].endsAt"},
		{name: "offer with a provider source", change: func(d map[string]any) {
			accountOf(d, 0)["offers"] = []any{validOffer()}
			accountOf(d, 0)["offers"].([]any)[0].(map[string]any)["source"] = "provider" //nolint:forcetypeassert // built above
		}, field: "accounts[0].offers[0].source"},
		{name: "offer start of the wrong type", change: func(d map[string]any) {
			accountOf(d, 0)["offers"] = []any{validOffer()}
			accountOf(d, 0)["offers"].([]any)[0].(map[string]any)["startsAt"] = 5 //nolint:forcetypeassert // built above
		}, field: "accounts[0].offers[0].startsAt"},
		{name: "offer start not a date", change: func(d map[string]any) {
			accountOf(d, 0)["offers"] = []any{validOffer()}
			accountOf(d, 0)["offers"].([]any)[0].(map[string]any)["startsAt"] = "tomorrow" //nolint:forcetypeassert // built above
		}, field: "accounts[0].offers[0].startsAt"},
		{name: "offer end not a date", change: func(d map[string]any) {
			accountOf(d, 0)["offers"] = []any{validOffer()}
			accountOf(d, 0)["offers"].([]any)[0].(map[string]any)["endsAt"] = "next week" //nolint:forcetypeassert // built above
		}, field: "accounts[0].offers[0].endsAt"},
		{name: "21 offers", change: func(d map[string]any) {
			offers := make([]any, 21)
			for i := range offers {
				offers[i] = validOffer()
			}
			accountOf(d, 0)["offers"] = offers
		}, field: "accounts[0].offers"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			existing := store.Account{ID: "existing", Provider: "claude", Enabled: true, Schedule: store.Schedule{HoursPerDay: 8}}
			api := newSettingsAPI(t, store.Empty().Settings, existing)
			before := api.st.Snapshot()
			body := c.body
			if c.change != nil {
				doc := validDocument()
				c.change(doc)
				data, err := json.Marshal(doc)
				if err != nil {
					t.Fatal(err)
				}
				body = string(data)
			}
			w := api.do(t, http.MethodPut, "/api/v1/settings", body)
			var got struct {
				SchemaVersion int `json:"schemaVersion"`
				Error         struct {
					Code, Message, Reason string
				} `json:"error"`
			}
			if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || w.Code != http.StatusBadRequest {
				t.Fatalf("status %d body %s", w.Code, w.Body)
			}
			if got.SchemaVersion != 1 || got.Error.Code != "usage" || got.Error.Reason != "invalid_settings" ||
				!strings.HasPrefix(got.Error.Message, c.field+": ") {
				t.Errorf("body %s; want a usage error, reason invalid_settings, message on %s", w.Body, c.field)
			}
			if !reflect.DeepEqual(api.st.Snapshot(), before) || api.loop.changed != nil {
				t.Error("an invalid document changed the store or told the loop")
			}
		})
	}
}

// The error document of invalid settings is stable
// (fixture contract/v1/service/error-invalid-settings.json).
func TestInvalidSettingsFixture(t *testing.T) {
	t.Parallel()
	api := newSettingsAPI(t, store.Empty().Settings)
	doc := validDocument()
	accountOf(doc, 1)["renewalDay"] = 40
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	w := api.do(t, http.MethodPut, "/api/v1/settings", string(data))
	if want := string(fixture(t, "service/error-invalid-settings")); w.Code != http.StatusBadRequest || w.Body.String() != want {
		t.Errorf("status %d body %s; want %s", w.Code, w.Body, want)
	}
}

// A secret sent along (a token field a client should not send) is neither
// stored nor echoed: the settings document has no field for it (#179).
func TestSettingsCarryNoSecret(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	st, err := store.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	api := &apiFixture{st: st, loop: &fakeLoop{}}
	doc := validDocument()
	doc["token"] = "ghp_topsecret"
	accountOf(doc, 0)["token"] = "ghp_topsecret"
	accountOf(doc, 0)["clientSecret"] = "ghp_topsecret"
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	w := api.do(t, http.MethodPut, "/api/v1/settings", string(data))
	if w.Code != http.StatusOK {
		t.Fatalf("status %d body %s", w.Code, w.Body)
	}
	file, err := os.ReadFile(filepath.Join(dir, store.FileName))
	if err != nil {
		t.Fatal(err)
	}
	for name, out := range map[string]string{"answer": w.Body.String(), "store.json": string(file)} {
		if strings.Contains(out, "ghp_topsecret") {
			t.Errorf("the secret reached the %s", name)
		}
	}
}

func TestSettingsMethods(t *testing.T) {
	t.Parallel()
	api := newSettingsAPI(t, store.Empty().Settings)
	for _, method := range []string{http.MethodPost, http.MethodDelete, http.MethodPatch} {
		if w := api.do(t, method, "/api/v1/settings", "{}"); w.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s: status %d; want 405", method, w.Code)
		}
	}
}

// A body over the limit is refused without being read whole.
func TestPutSettingsBodyLimit(t *testing.T) {
	t.Parallel()
	api := newSettingsAPI(t, store.Empty().Settings)
	body := `{"schemaVersion":1,"x":"` + strings.Repeat("a", 300<<10) + `"}`
	w := api.do(t, http.MethodPut, "/api/v1/settings", body)
	if w.Code != http.StatusRequestEntityTooLarge || !strings.Contains(w.Body.String(), `"reason":"invalid_settings"`) {
		t.Errorf("status %d body %.200s; want 413 with an invalid_settings error", w.Code, w.Body)
	}
}

// HYP#68: an app older than the notification level sends none; the stored
// level stays.
func TestPutSettingsWithoutLevelKeepsIt(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("the fixture's binaryPath is a Unix absolute path")
	}
	before := store.Empty().Settings
	before.Notifications = store.NotificationsOff
	api := newSettingsAPI(t, before)
	var doc map[string]any
	if err := json.Unmarshal(fixture(t, "service/settings"), &doc); err != nil {
		t.Fatal(err)
	}
	delete(settingsOf(doc), "notifications")
	body, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	if w := api.do(t, http.MethodPut, "/api/v1/settings", string(body)); w.Code != http.StatusOK {
		t.Fatalf("status %d body %s", w.Code, w.Body)
	}
	if got := api.st.Snapshot().Settings.Notifications; got != store.NotificationsOff {
		t.Errorf("notifications = %q, want off kept", got)
	}
}
