package pacinglog_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/insights"
	"github.com/suppressio/aipermiler/gocore/internal/pacinglog"
	"github.com/suppressio/aipermiler/gocore/internal/store"
	"github.com/suppressio/aipermiler/gocore/internal/usage"
)

var cet = time.FixedZone("CET", 3600)

func at(month time.Month, day, hour int) time.Time {
	return time.Date(2026, month, day, hour, 0, 0, 0, cet)
}

func ptr[T any](v T) *T { return &v }

// state has every field that must stay out of the log filled in.
func state() store.State {
	s := store.Empty()
	s.Accounts = []store.Account{{
		ID: "copilot-1", Provider: "copilot", Label: "Secret label", Enabled: true, RenewalDay: 5,
		Schedule: store.Schedule{Enabled: true, Days: [7]float64{0, 1, 1, 1, 1, 1, 0}, HoursPerDay: 8},
		Host:     "secret.ghe.com", BinaryPath: ptr("/secret/bin"),
	}}
	return s
}

func read(used float64) usage.Usage {
	return usage.Usage{PlanTier: ptr("secret plan"), QuotaWindows: []usage.QuotaWindow{
		{
			ID: "weekly", Label: "Secret window", PeriodType: usage.PeriodRollingDays, PeriodLength: ptr(7.0),
			Unit: usage.UnitPercentage, Used: used, Total: ptr(100.0), ResetsAt: ptr(time.Date(2026, 12, 30, 21, 0, 0, 0, time.UTC)),
		},
		{ID: "credits", PeriodType: usage.PeriodBillingCycle, Unit: usage.UnitCount, Used: 12},
	}}
}

func lines(t *testing.T, dir, month string) []string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, "pacing-log", month+".jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
}

func types(t *testing.T, all []string) []string {
	t.Helper()
	out := make([]string, 0, len(all))
	for _, line := range all {
		var head struct {
			Type string    `json:"type"`
			At   time.Time `json:"at"`
		}
		if err := json.Unmarshal([]byte(line), &head); err != nil || head.At.IsZero() {
			t.Fatalf("bad line %q: %v", line, err)
		}
		out = append(out, head.Type)
	}
	return out
}

func mustRead(t *testing.T, log *pacinglog.Log, when time.Time, s store.State, used float64) {
	t.Helper()
	if err := log.Read(when, s, "copilot-1", read(used)); err != nil {
		t.Fatal(err)
	}
}

// The exact lines (#512): the settings before the read they apply to, the
// values as read, the local offset in the time and nothing private.
func TestReadLines(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	log := pacinglog.New(dir, "0.7.3", cet)
	mustRead(t, log, at(12, 27, 10), state(), 28.999999999999996)
	want := []string{
		`{"type":"settings","at":"2026-12-27T10:00:00+01:00","core":"0.7.3","notifications":"all","accounts":[{"id":"copilot-1","provider":"copilot","enabled":true,"renewalDay":5,"schedule":{"enabled":true,"days":[0,1,1,1,1,1,0],"hoursPerDay":8},"localInsights":false}]}`,
		`{"type":"read","at":"2026-12-27T10:00:00+01:00","account":"copilot-1","subscriptionRenewsAt":null,"windows":[{"id":"weekly","kind":"rolling-days","length":7,"unit":"percentage","used":28.999999999999996,"total":100,"resetsAt":"2026-12-30T21:00:00Z"},{"id":"credits","kind":"billing-cycle","length":null,"unit":"count","used":12,"total":null,"resetsAt":null}]}`,
	}
	got := lines(t, dir, "2026-12")
	if !slices.Equal(got, want) {
		t.Errorf("lines:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if strings.Contains(strings.ToLower(strings.Join(got, "")), "secret") {
		t.Error("a label, host, path or plan is in the log")
	}
	if runtime.GOOS != "windows" {
		for path, mode := range map[string]os.FileMode{"pacing-log": 0o700, "pacing-log/2026-12.jsonl": 0o600} {
			info, err := os.Stat(filepath.Join(dir, path))
			if err != nil || info.Mode().Perm() != mode {
				t.Errorf("%s: %v %v; want %v", path, info.Mode().Perm(), err, mode)
			}
		}
	}
}

// The settings are written again when they change, in a new file, and by a new
// process, never otherwise.
func TestSettingsLines(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	log := pacinglog.New(dir, "v", cet)
	s := state()
	mustRead(t, log, at(11, 30, 10), s, 1)
	mustRead(t, log, at(11, 30, 11), s, 2)
	s.Settings.RefreshIntervalMinutes = 5 // not a pacing input
	mustRead(t, log, at(11, 30, 12), s, 3)
	s = state()
	s.Accounts[0].Schedule.HoursPerDay = 6
	mustRead(t, log, at(11, 30, 13), s, 4)
	mustRead(t, log, at(12, 1, 0), s, 5)
	mustRead(t, pacinglog.New(dir, "v", cet), at(12, 1, 1), s, 6)

	if got, want := types(t, lines(t, dir, "2026-11")), []string{"settings", "read", "read", "read", "settings", "read"}; !slices.Equal(got, want) {
		t.Errorf("November = %v; want %v", got, want)
	}
	if got, want := types(t, lines(t, dir, "2026-12")), []string{"settings", "read", "settings", "read"}; !slices.Equal(got, want) {
		t.Errorf("December = %v; want %v", got, want)
	}
}

// The closed days of the count are written with the first one of each day. The
// count starts 8x24 hours back, inside the 19th: that day is not whole.
func TestLocalDays(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	log := pacinglog.New(dir, "v", cet)
	result := &insights.Result{
		WindowDays: 8, SessionsAnalyzed: 3, TopTools: []insights.ToolShare{{Name: "Secret tool"}},
		Daily: []insights.DailyTokens{
			{Date: "2026-12-19", OutputTokens: 3},
			{Date: "2026-12-25", OutputTokens: 100, HighContextOutputTokens: 40},
			{Date: "2026-12-26", OutputTokens: 50},
			{Date: "2026-12-27", OutputTokens: 7}, // today, still running
		},
		FirstSessionStartByDay: map[string]string{"2026-12-25": "2026-12-25T08:00:00Z", "2026-12-27": "2026-12-27T08:00:00Z"},
	}
	for _, when := range []time.Time{at(12, 27, 10), at(12, 27, 12)} {
		if err := log.LocalDays(when, result); err != nil {
			t.Fatal(err)
		}
	}
	want := `{"type":"days","at":"2026-12-27T10:00:00+01:00","from":"2026-12-20","days":[{"date":"2026-12-25","outputTokens":100,"highContextOutputTokens":40,"firstSession":"2026-12-25T08:00:00Z"},{"date":"2026-12-26","outputTokens":50,"highContextOutputTokens":0}]}`
	if got := lines(t, dir, "2026-12"); !slices.Equal(got, []string{want}) {
		t.Errorf("lines %s; want one: %s", got, want)
	}
	if err := log.LocalDays(at(12, 28, 9), result); err != nil {
		t.Fatal(err)
	}
	if got := lines(t, dir, "2026-12"); len(got) != 2 || !strings.Contains(got[1], `"2026-12-27"`) {
		t.Errorf("the next day: %s; want a second line with 12-27 closed", got)
	}
	if err := log.LocalDays(at(12, 29, 9), nil); err != nil {
		t.Errorf("no count: %v", err)
	}
}

// A month goes once all of it is older than the retention; other files stay.
func TestRetention(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	folder := filepath.Join(dir, "pacing-log")
	if err := os.MkdirAll(folder, 0o700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"2026-08.jsonl", "2026-09.jsonl", "2026-10.jsonl", "notes.jsonl", "2026-08.jsonl.bak", "2026-13.jsonl"} {
		if err := os.WriteFile(filepath.Join(folder, name), []byte("{}\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	names := func() []string {
		entries, err := os.ReadDir(folder)
		if err != nil {
			t.Fatal(err)
		}
		out := make([]string, 0, len(entries))
		for _, e := range entries {
			out = append(out, e.Name())
		}
		return out
	}
	log := pacinglog.New(dir, "v", cet)
	// 90 days before 12-29 is 09-30: September's last day is still kept.
	mustRead(t, log, at(12, 29, 10), state(), 1)
	if got, want := names(), []string{"2026-08.jsonl.bak", "2026-09.jsonl", "2026-10.jsonl", "2026-12.jsonl", "2026-13.jsonl", "notes.jsonl"}; !slices.Equal(got, want) {
		t.Errorf("files = %v; want %v", got, want)
	}
	mustRead(t, log, at(12, 30, 10), state(), 1)
	if slices.Contains(names(), "2026-09.jsonl") {
		t.Error("September is still there the day it is wholly older than 90 days")
	}
	// No retention (a hand-edited store) is the default one, as for the history.
	if err := os.WriteFile(filepath.Join(folder, "2026-09.jsonl"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	s := state()
	s.Settings.RetentionDays = 0
	mustRead(t, log, at(12, 31, 10), s, 1)
	if got, want := names(), []string{"2026-08.jsonl.bak", "2026-10.jsonl", "2026-12.jsonl", "2026-13.jsonl", "notes.jsonl"}; !slices.Equal(got, want) {
		t.Errorf("files with no retention = %v; want %v", got, want)
	}
}

// A line cut by a crash stays alone: the next one starts on its own line.
func TestCutLine(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	mustRead(t, pacinglog.New(dir, "v", cet), at(12, 27, 10), state(), 1)
	path := filepath.Join(dir, "pacing-log", "2026-12.jsonl")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, data[:len(data)-20], 0o600); err != nil {
		t.Fatal(err)
	}
	mustRead(t, pacinglog.New(dir, "v", cet), at(12, 27, 11), state(), 2)
	got := lines(t, dir, "2026-12")
	if len(got) != 4 || json.Valid([]byte(got[1])) {
		t.Fatalf("lines = %q; want 4 with the second one cut", got)
	}
	types(t, got[2:])
}

// After a failure the settings are still due: the next write that works has them.
func TestFailureThenRecovery(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	blocker := filepath.Join(dir, "pacing-log")
	if err := os.WriteFile(blocker, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	log := pacinglog.New(dir, "v", cet)
	if err := log.Read(at(12, 27, 10), state(), "copilot-1", read(1)); err == nil {
		t.Fatal("no error with a file in the folder's place")
	}
	if err := os.Remove(blocker); err != nil {
		t.Fatal(err)
	}
	mustRead(t, log, at(12, 27, 11), state(), 2)
	if got, want := types(t, lines(t, dir, "2026-12")), []string{"settings", "read"}; !slices.Equal(got, want) {
		t.Errorf("lines = %v; want %v", got, want)
	}
}

// Without a log (tests, a loop of its own) nothing is written.
func TestNilLog(t *testing.T) {
	t.Parallel()
	var log *pacinglog.Log
	if err := log.Read(at(12, 27, 10), state(), "a", read(1)); err != nil {
		t.Error(err)
	}
	if err := log.LocalDays(at(12, 27, 10), &insights.Result{}); err != nil {
		t.Error(err)
	}
}

// A read with offers logs them on its read line, and a window of unknown
// period logs "kind":null; without offers the line is unchanged (#545).
func TestReadLineWithOffers(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	log := pacinglog.New(dir, "0.7.3", cet)
	starts := time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)
	ends := time.Date(2026, 12, 31, 0, 0, 0, 0, time.UTC)
	values := usage.Usage{QuotaWindows: []usage.QuotaWindow{
		{ID: "weekly", Label: "Secret window", PeriodType: usage.PeriodRollingDays, PeriodLength: ptr(7.0),
			Unit: usage.UnitPercentage, Used: 29, Total: ptr(100.0), ResetsAt: ptr(time.Date(2026, 12, 30, 21, 0, 0, 0, time.UTC))},
		{ID: "bonus", Label: "Secret bonus", PeriodType: usage.PeriodBillingCycle, Unit: usage.UnitPercentage, Used: 4},
	}, Offers: []usage.Offer{{
		Label: "2x", Factor: 2, UpTo: true, Windows: []string{"weekly"}, Source: usage.OfferProvider, StartsAt: &starts, EndsAt: &ends,
	}}}
	if err := log.Read(at(12, 27, 10), state(), "copilot-1", values); err != nil {
		t.Fatal(err)
	}
	got := lines(t, dir, "2026-12")
	want := []string{
		`{"type":"settings","at":"2026-12-27T10:00:00+01:00","core":"0.7.3","notifications":"all","accounts":[{"id":"copilot-1","provider":"copilot","enabled":true,"renewalDay":5,"schedule":{"enabled":true,"days":[0,1,1,1,1,1,0],"hoursPerDay":8},"localInsights":false}]}`,
		`{"type":"read","at":"2026-12-27T10:00:00+01:00","account":"copilot-1","subscriptionRenewsAt":null,"windows":[{"id":"weekly","kind":"rolling-days","length":7,"unit":"percentage","used":29,"total":100,"resetsAt":"2026-12-30T21:00:00Z"},{"id":"bonus","kind":"billing-cycle","length":null,"unit":"percentage","used":4,"total":null,"resetsAt":null}],"offers":[{"label":"2x","factor":2,"upTo":true,"windows":["weekly"],"startsAt":"2026-12-20T00:00:00Z","endsAt":"2026-12-31T00:00:00Z","source":"provider"}]}`,
	}
	if !slices.Equal(got, want) {
		t.Errorf("lines:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}
