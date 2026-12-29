package mistral_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/mistral"
	"github.com/suppressio/aipermiler/gocore/internal/usage"
)

func ptr[T any](value T) *T { return &value }

func fixture(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func at(value string) *time.Time {
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		panic(err)
	}
	return &parsed
}

func asUsageError(t *testing.T, err error) *usage.Error {
	t.Helper()
	var known *usage.Error
	if !errors.As(err, &known) {
		t.Fatalf("error %v (%T) is not a usage.Error", err, err)
	}
	return known
}

func month(id, label string, used float64) usage.QuotaWindow {
	return usage.QuotaWindow{ID: id, Label: label, PeriodType: usage.PeriodBillingCycle, PeriodLength: ptr(1.0),
		Unit: usage.UnitPercentage, Used: used, Total: ptr(100.0), ResetsAt: at("2027-01-01T00:00:00Z")}
}

func inner(id, label, name string, used float64, reset *time.Time) usage.QuotaWindow {
	window := usage.QuotaWindow{ID: id, Label: label, Unit: usage.UnitPercentage, Used: used, Total: ptr(100.0), ResetsAt: reset}
	if name == "week" {
		window.PeriodType, window.PeriodLength = usage.PeriodRollingDays, ptr(7.0)
	} else {
		window.PeriodType, window.PeriodLength = usage.PeriodRollingHours, ptr(5.0)
	}
	return window
}

func assertDrift(t *testing.T, err error, data []byte, endpoint string) {
	t.Helper()
	e := asUsageError(t, err)
	if e.Code != usage.CodeFormatDrift || e.Endpoint != endpoint || e.Shape == nil {
		t.Fatalf("drift error = %#v", e)
	}
	var decoded any
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(e.Shape, usage.ExtractShape(decoded)) {
		t.Errorf("shape = %#v", e.Shape)
	}
	encoded, _ := json.Marshal(e.Shape)
	for _, value := range []string{"INDIVIDUAL", "42.5", "synthetic-value-never-in-shape", "user", "week"} {
		if strings.Contains(string(encoded), value) {
			t.Errorf("shape contains value %q: %s", value, encoded)
		}
	}
}

func TestMappingFixtures(t *testing.T) {
	t.Parallel()
	subscription := fixture(t, "subscription")
	tests := []struct {
		name    string
		budget  string
		windows []usage.QuotaWindow
		drift   bool
	}{
		{name: "separate", budget: "budget-separate", windows: []usage.QuotaWindow{
			month("mistral-api-month", "API (monthly)", 3.5),
			month("mistral-vibe-month", "Vibe (monthly)", 42.5),
			inner("mistral-vibe-week", "Vibe weekly", "week", 40, at("2026-12-30T09:00:00Z")),
			inner("mistral-vibe-5h", "Vibe 5-hour", "5h", 10, at("2026-12-29T18:00:00Z")),
		}},
		{name: "merged", budget: "budget-merged", windows: []usage.QuotaWindow{
			month("mistral-merged-month", "Merged API + Vibe (monthly)", 42.5),
			inner("mistral-merged-week", "Merged weekly", "week", 40, at("2026-12-30T09:00:00Z")),
		}},
		{name: "absent API allowance", budget: "budget-absent", windows: []usage.QuotaWindow{
			month("mistral-vibe-month", "Vibe (monthly)", 12),
		}},
		{name: "null inner reset omitted", budget: "budget-null-reset", windows: []usage.QuotaWindow{
			month("mistral-api-month", "API (monthly)", 3.5),
			month("mistral-vibe-month", "Vibe (monthly)", 42.5),
			inner("mistral-vibe-5h", "Vibe 5-hour", "5h", 10, at("2026-12-29T18:00:00Z")),
		}},
		{name: "unknown window", budget: "budget-unknown", drift: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			budget := fixture(t, tt.budget)
			got, err := mistral.MapForTest(subscription, budget)
			if tt.drift {
				assertDrift(t, err, budget, mistral.BudgetEndpoint)
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			want := usage.Usage{PlanTier: ptr("INDIVIDUAL"), QuotaWindows: tt.windows}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("usage = %#v; want %#v", got, want)
			}
		})
	}
}

func TestMappingRejectsUnknownAndInvalidShapes(t *testing.T) {
	t.Parallel()
	api := `"api_budget":{"included":true,"reset_at":"2027-01-01T00:00:00Z","usage_percentage":1,"windows":[]}`
	vibe := `"vibe_budget":{"included":true,"reset_at":"2027-01-01T00:00:00Z","usage_percentage":2,"windows":[]}`
	tests := []struct {
		name   string
		budget string
	}{
		{"unknown root field", `{` + api + `,` + vibe + `,"surprise":true}`},
		{"root alias differs from API", `{` + api + `,` + vibe + `,"usage_percentage":99}`},
		{"null root alias", `{` + api + `,` + vibe + `,"usage_percentage":null}`},
		{"unknown detail field", `{"api_budget":{"included":true,"reset_at":"2027-01-01T00:00:00Z","usage_percentage":1,"windows":[],"surprise":true},` + vibe + `}`},
		{"unknown window field", `{` + api + `,"vibe_budget":{"included":true,"reset_at":"2027-01-01T00:00:00Z","usage_percentage":2,"windows":[{"counts_for":"user","included":true,"name":"week","resets_at":"2026-12-30T09:00:00Z","usage_percentage":1,"surprise":true}]}}`},
		{"missing required percentage", `{` + api + `,"vibe_budget":{"included":true,"reset_at":"2027-01-01T00:00:00Z","windows":[]}}`},
		{"percentage over 100", `{` + api + `,"vibe_budget":{"included":true,"reset_at":"2027-01-01T00:00:00Z","usage_percentage":101,"windows":[]}}`},
		{"negative percentage", `{` + api + `,"vibe_budget":{"included":true,"reset_at":"2027-01-01T00:00:00Z","usage_percentage":-1,"windows":[]}}`},
		{"unknown counts_for", `{` + api + `,"vibe_budget":{"included":true,"reset_at":"2027-01-01T00:00:00Z","usage_percentage":2,"windows":[{"counts_for":"group","included":true,"name":"week","resets_at":"2026-12-30T09:00:00Z","usage_percentage":1}]}}`},
		{"missing inner reset", `{` + api + `,"vibe_budget":{"included":true,"reset_at":"2027-01-01T00:00:00Z","usage_percentage":2,"windows":[{"counts_for":"user","included":true,"name":"week","usage_percentage":1}]}}`},
		{"API inner window is not documented", `{"api_budget":{"included":true,"reset_at":"2027-01-01T00:00:00Z","usage_percentage":1,"windows":[{"counts_for":"user","included":true,"name":"week","resets_at":"2026-12-30T09:00:00Z","usage_percentage":1}]},` + vibe + `}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			_, err := mistral.MapForTest(fixture(t, "subscription"), []byte(tt.budget))
			assertDrift(t, err, []byte(tt.budget), mistral.BudgetEndpoint)
		})
	}
}

func TestMappingSubscriptionDrift(t *testing.T) {
	t.Parallel()
	for _, data := range []string{`{}`, `{"plan_name":null}`, `{"plan_name":"INDIVIDUAL","surprise":true}`} {
		_, err := mistral.MapForTest([]byte(data), fixture(t, "budget-separate"))
		assertDrift(t, err, []byte(data), mistral.SubscriptionEndpoint)
	}
}

func TestMappingScopesAndDuplicates(t *testing.T) {
	t.Parallel()
	budget := []byte(`{"api_budget":{"included":false,"reset_at":"2027-01-01T00:00:00Z","usage_percentage":0,"windows":[]},"vibe_budget":{"included":true,"reset_at":"2027-01-01T00:00:00Z","usage_percentage":2,"windows":[` +
		`{"counts_for":"customer","included":true,"name":"week","resets_at":"2026-12-30T09:00:00Z","usage_percentage":99},` +
		`{"counts_for":"member","included":true,"name":"week","resets_at":"2026-12-30T09:00:00Z","usage_percentage":20},` +
		`{"counts_for":"user","included":true,"name":"week","resets_at":"2026-12-30T09:00:00Z","usage_percentage":10},` +
		`{"counts_for":"user","included":true,"name":"week","resets_at":"2026-12-30T09:00:00Z","usage_percentage":99}]},"merged":false}`)
	got, err := mistral.MapForTest(fixture(t, "subscription"), budget)
	if err != nil {
		t.Fatal(err)
	}
	want := []usage.QuotaWindow{
		month("mistral-vibe-month", "Vibe (monthly)", 2),
		inner("mistral-vibe-member-week", "Vibe weekly (member)", "week", 20, at("2026-12-30T09:00:00Z")),
		inner("mistral-vibe-week", "Vibe weekly", "week", 10, at("2026-12-30T09:00:00Z")),
	}
	if !reflect.DeepEqual(got.QuotaWindows, want) {
		t.Errorf("windows = %#v; want %#v", got.QuotaWindows, want)
	}
}

func TestMappingMergedBudgetsMustAgree(t *testing.T) {
	t.Parallel()
	budget := []byte(`{"api_budget":{"included":true,"reset_at":"2027-01-01T00:00:00Z","usage_percentage":1,"windows":[]},"vibe_budget":{"included":true,"reset_at":"2027-01-01T00:00:00Z","usage_percentage":2,"windows":[]},"merged":true}`)
	_, err := mistral.MapForTest(fixture(t, "subscription"), budget)
	assertDrift(t, err, budget, mistral.BudgetEndpoint)
}

func TestMappingNoIncludedBudgetsIsAKnownEmptyState(t *testing.T) {
	t.Parallel()
	budget := []byte(`{"api_budget":{"included":false,"reset_at":"2027-01-01T00:00:00Z","usage_percentage":0,"windows":[]},"vibe_budget":{"included":false,"reset_at":"2027-01-01T00:00:00Z","usage_percentage":0,"windows":[]},"merged":false}`)
	got, err := mistral.MapForTest(fixture(t, "subscription"), budget)
	if err != nil || len(got.QuotaWindows) != 0 {
		t.Fatalf("usage = %+v, err = %v", got, err)
	}
}
