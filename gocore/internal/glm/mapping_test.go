package glm_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/glm"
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

func fiveHour(used float64, reset *time.Time) usage.QuotaWindow {
	return usage.QuotaWindow{ID: "glm-5h", Label: "5-hour credits", PeriodType: usage.PeriodRollingHours, PeriodLength: ptr(5.0), Unit: usage.UnitCount,
		Used: used, Total: ptr(2000.0), ResetsAt: reset}
}

func weekly(used float64, reset *time.Time) usage.QuotaWindow {
	return usage.QuotaWindow{ID: "glm-7d", Label: "Weekly credits", PeriodType: usage.PeriodRollingDays, PeriodLength: ptr(7.0), Unit: usage.UnitCount,
		Used: used, Total: ptr(10000.0), ResetsAt: reset}
}

func asUsageError(t *testing.T, err error) *usage.Error {
	t.Helper()
	var known *usage.Error
	if !errors.As(err, &known) {
		t.Fatalf("error %v (%T) is not a usage.Error", err, err)
	}
	return known
}

// assertDrift: format_drift with the endpoint label and the shape of the whole
// document, values excluded.
func assertDrift(t *testing.T, err error, data []byte) {
	t.Helper()
	e := asUsageError(t, err)
	if e.Code != usage.CodeFormatDrift || e.Endpoint != glm.EndpointLabel || e.Message != "GLM: no quota window recognized in the response" {
		t.Fatalf("drift error = %#v", e)
	}
	var decoded any
	if decodeErr := json.Unmarshal(data, &decoded); decodeErr != nil {
		t.Fatal(decodeErr)
	}
	if !reflect.DeepEqual(e.Shape, usage.ExtractShape(decoded)) {
		t.Errorf("shape = %#v", e.Shape)
	}
	encoded, _ := json.Marshal(e.Shape)
	// The shape holds field names and type names only: no value, no number.
	for _, value := range []string{"lite", "pro", "synthetic-value-never-in-shape", "CREDIT_LIMIT", "TIME_LIMIT"} {
		if strings.Contains(string(encoded), value) {
			t.Errorf("shape contains value %q: %s", value, encoded)
		}
	}
	if strings.ContainsAny(string(encoded), "0123456789") {
		t.Errorf("shape contains a number: %s", encoded)
	}
}

// The fixtures keep the real shape of the Lite plan answer with synthetic
// numbers (#389): windows are recognized by (type, unit, number), never by
// position.
func TestMappingFixtures(t *testing.T) {
	t.Parallel()
	five := fiveHour(500, ptr(time.UnixMilli(1795989661525).UTC()))
	week := weekly(2500, ptr(time.UnixMilli(1796519274984).UTC()))
	tests := []struct {
		name    string
		plan    *string
		windows []usage.QuotaWindow
		code    usage.Code
		reason  string
	}{
		{name: "lite", plan: ptr("lite"), windows: []usage.QuotaWindow{five, week}},
		{name: "unknown-shape", code: usage.CodeFormatDrift},
		{name: "error-401", code: usage.CodeSignedOut, reason: glm.ReasonTokenRejected},
		{name: "error-1001", code: usage.CodeSignedOut, reason: glm.ReasonNotConnected},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			data := fixture(t, tt.name)
			got, err := glm.MapForTest(data)
			if tt.code == usage.CodeFormatDrift {
				assertDrift(t, err, data)
				return
			}
			if tt.code != "" {
				if e := asUsageError(t, err); e.Code != tt.code || e.Reason != tt.reason {
					t.Fatalf("%+v; want %s/%s", e, tt.code, tt.reason)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if want := (usage.Usage{PlanTier: tt.plan, QuotaWindows: tt.windows}); !reflect.DeepEqual(got, want) {
				t.Errorf("usage = %#v; want %#v", got, want)
			}
		})
	}
}

func TestMappingEdges(t *testing.T) {
	t.Parallel()
	reset := ptr(time.UnixMilli(1795989661525).UTC())
	entry := func(extra string) string {
		return `{"type":"CREDIT_LIMIT","unit":3,"number":5,"usage":2000,"currentValue":271` + extra + `}`
	}
	tests := []struct {
		name, data string
		windows    []usage.QuotaWindow
		plan       *string
		code       usage.Code
		reason     string
	}{
		{"reverse order kept, unknown entries ignored",
			`{"success":true,"data":{"level":"pro","limits":[{"type":"TIME_LIMIT","unit":2,"number":1,"usage":100,"currentValue":3,"nextResetTime":1796000000000},` +
				`{"type":"CREDIT_LIMIT","unit":6,"number":1,"usage":60000,"currentValue":965,"nextResetTime":1796519274984},` +
				`{"type":"CREDIT_LIMIT","unit":3,"number":5,"usage":12000,"currentValue":271,"nextResetTime":1795989661525},{"type":"CREDIT_LIMIT","unit":4,"number":5,"currentValue":1}]}}`,
			[]usage.QuotaWindow{
				{ID: "glm-7d", Label: "Weekly credits", PeriodType: usage.PeriodRollingDays, PeriodLength: ptr(7.0), Unit: usage.UnitCount, Used: 965, Total: ptr(60000.0), ResetsAt: ptr(time.UnixMilli(1796519274984).UTC())},
				{ID: "glm-5h", Label: "5-hour credits", PeriodType: usage.PeriodRollingHours, PeriodLength: ptr(5.0), Unit: usage.UnitCount, Used: 271, Total: ptr(12000.0), ResetsAt: reset},
			}, ptr("pro"), "", ""},
		{"no usage: count without a total", `{"success":true,"data":{"limits":[{"type":"CREDIT_LIMIT","unit":3,"number":5,"currentValue":271,"nextResetTime":1795989661525}]}}`,
			[]usage.QuotaWindow{{ID: "glm-5h", Label: "5-hour credits", PeriodType: usage.PeriodRollingHours, PeriodLength: ptr(5.0), Unit: usage.UnitCount, Used: 271, ResetsAt: reset}}, nil, "", ""},
		{"reset absent, zero or negative is null", `{"success":true,"data":{"limits":[{"type":"CREDIT_LIMIT","unit":3,"number":5,"usage":2000,"currentValue":1},{"type":"CREDIT_LIMIT","unit":6,"number":1,"usage":1,"currentValue":1,"nextResetTime":0},{"type":"CREDIT_LIMIT","unit":6,"number":1,"usage":1,"currentValue":1,"nextResetTime":-5}]}}`,
			[]usage.QuotaWindow{fiveHour(1, nil), {ID: "glm-7d", Label: "Weekly credits", PeriodType: usage.PeriodRollingDays, PeriodLength: ptr(7.0), Unit: usage.UnitCount, Used: 1, Total: ptr(1.0)}}, nil, "", ""},
		{"reset out of range is null", `{"success":true,"data":{"limits":[{"type":"CREDIT_LIMIT","unit":3,"number":5,"usage":2000,"currentValue":1,"nextResetTime":1e20}]}}`,
			[]usage.QuotaWindow{fiveHour(1, nil)}, nil, "", ""},
		{"duplicate: the first wins", `{"success":true,"data":{"limits":[` + entry(`,"nextResetTime":1795989661525`) + `,` + entry(`,"nextResetTime":1`) + `]}}`,
			[]usage.QuotaWindow{fiveHour(271, reset)}, nil, "", ""},
		{"missing currentValue skipped", `{"success":true,"data":{"limits":[{"type":"CREDIT_LIMIT","unit":3,"number":5,"usage":2000},{"type":"CREDIT_LIMIT","unit":6,"number":1,"usage":1,"currentValue":2}]}}`,
			[]usage.QuotaWindow{{ID: "glm-7d", Label: "Weekly credits", PeriodType: usage.PeriodRollingDays, PeriodLength: ptr(7.0), Unit: usage.UnitCount, Used: 2, Total: ptr(1.0)}}, nil, "", ""},
		{"negative values skipped", `{"success":true,"data":{"limits":[{"type":"CREDIT_LIMIT","unit":3,"number":5,"currentValue":-1},{"type":"CREDIT_LIMIT","unit":6,"number":1,"currentValue":1,"usage":-1},{"type":"CREDIT_LIMIT","unit":6,"number":1,"currentValue":1,"usage":0}]}}`,
			[]usage.QuotaWindow{{ID: "glm-7d", Label: "Weekly credits", PeriodType: usage.PeriodRollingDays, PeriodLength: ptr(7.0), Unit: usage.UnitCount, Used: 1, Total: ptr(0.0)}}, nil, "", ""},
		{"fractional credits kept", `{"success":true,"data":{"limits":[{"type":"CREDIT_LIMIT","unit":3,"number":5,"usage":2000.5,"currentValue":271.25,"nextResetTime":1795989661525.9}]}}`,
			[]usage.QuotaWindow{{ID: "glm-5h", Label: "5-hour credits", PeriodType: usage.PeriodRollingHours, PeriodLength: ptr(5.0), Unit: usage.UnitCount, Used: 271.25, Total: ptr(2000.5), ResetsAt: reset}}, nil, "", ""},
		{"only unknown (type, unit, number): drift", `{"success":true,"data":{"level":"lite","limits":[{"type":"CREDIT_LIMIT","unit":3,"number":1,"currentValue":1},{"type":"TOKENS_LIMIT","unit":3,"number":5,"currentValue":1}]}}`, nil, nil, usage.CodeFormatDrift, ""},
		{"empty limits: drift", `{"success":true,"data":{"level":"lite","limits":[]}}`, nil, nil, usage.CodeFormatDrift, ""},
		{"no data: drift", `{"code":200,"msg":"Operation successful","success":true}`, nil, nil, usage.CodeFormatDrift, ""},
		{"data of another type: drift", `{"success":true,"data":"lite"}`, nil, nil, usage.CodeFormatDrift, ""},
		{"limits of another type: drift", `{"success":true,"data":{"limits":{}}}`, nil, nil, usage.CodeFormatDrift, ""},
		{"entry of another type: drift", `{"success":true,"data":{"limits":[5,"x"]}}`, nil, nil, usage.CodeFormatDrift, ""},
		{"unit, number or currentValue as strings: skipped", `{"success":true,"data":{"limits":[{"type":"CREDIT_LIMIT","unit":"3","number":5,"currentValue":1},{"type":"CREDIT_LIMIT","unit":3,"number":5,"currentValue":"1"}]}}`, nil, nil, usage.CodeFormatDrift, ""},
		{"lowercase type is not the window: drift", `{"success":true,"data":{"limits":[{"type":"credit_limit","unit":3,"number":5,"currentValue":1}]}}`, nil, nil, usage.CodeFormatDrift, ""},
		{"level empty or absent: no plan tier", `{"success":true,"data":{"level":"","limits":[` + entry(``) + `]}}`, []usage.QuotaWindow{fiveHour(271, nil)}, nil, "", ""},
		{"another failed code: unavailable", `{"code":500,"msg":"synthetic failure","success":false}`, nil, nil, usage.CodeUnavailable, ""},
		{"failed code without a message: unavailable", `{"success":false}`, nil, nil, usage.CodeUnavailable, ""},
		{"not JSON: unavailable", `<html>synthetic</html>`, nil, nil, usage.CodeUnavailable, ""},
		{"an array: drift", `[]`, nil, nil, usage.CodeFormatDrift, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := glm.MapForTest([]byte(tt.data))
			if tt.code != "" {
				if e := asUsageError(t, err); e.Code != tt.code || e.Reason != tt.reason {
					t.Fatalf("%+v; want %s/%s", e, tt.code, tt.reason)
				}
				if tt.code == usage.CodeFormatDrift {
					assertDrift(t, err, []byte(tt.data))
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if want := (usage.Usage{PlanTier: tt.plan, QuotaWindows: tt.windows}); !reflect.DeepEqual(got, want) {
				t.Errorf("usage = %#v; want %#v", got, want)
			}
		})
	}
}

// A failed answer's message carries the code only: never z.ai's text, which
// could echo what it was sent.
func TestFailureMessages(t *testing.T) {
	t.Parallel()
	_, err := glm.MapForTest(fixture(t, "error-401"))
	if e := asUsageError(t, err); e.Code != usage.CodeSignedOut || !strings.Contains(e.Message, "401") || strings.Contains(e.Message, "token expired") || e.Endpoint != "" || e.Shape != nil {
		t.Fatalf("%+v", e)
	}
	_, err = glm.MapForTest(fixture(t, "error-1001"))
	if e := asUsageError(t, err); !strings.Contains(e.Message, "1001") {
		t.Fatalf("%+v", e)
	}
}
