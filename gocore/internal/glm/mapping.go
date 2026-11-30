package glm

import (
	"encoding/json"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/usage"
)

// EndpointLabel names the source in drift reports and the raw document.
const EndpointLabel = "GET api.z.ai/api/monitor/usage/quota/limit"

// Reasons inside the error codes (usage.Error.Reason).
const (
	ReasonNotConnected       = "not_connected"
	ReasonTokenRejected      = "token_rejected"
	ReasonKeyringUnavailable = "keyring_unavailable"
)

// z.ai's failure codes: the answer is HTTP 200 with success false (#389).
const (
	codeTokenRejected = 401 // wrong or expired key
	codeNoCredentials = 1001
)

// maxResetMillis is 9999-12-31T23:59:59.999Z: the JSON contract requires an RFC 3339 year.
const maxResetMillis = 253402300799999

// envelope is the whole answer. Errors come in it too, so success is read
// before anything else; only the fields the mapping uses are declared, so a
// change to another one is not a drift.
type envelope struct {
	Success *bool `json:"success"`
	Code    *int  `json:"code"`
	Data    *struct {
		Level  string            `json:"level"`
		Limits []json.RawMessage `json:"limits"`
	} `json:"data"`
}

// limitEntry is one window of the plan, recognized by (type, unit, number).
type limitEntry struct {
	Type          string   `json:"type"`
	Unit          *int     `json:"unit"`
	Number        *int     `json:"number"`
	Usage         *float64 `json:"usage"`
	CurrentValue  *float64 `json:"currentValue"`
	NextResetTime *float64 `json:"nextResetTime"`
}

// checkAnswer is read before the body by Fetch and RawResponse: a body that is
// not JSON, the failure an envelope states (z.ai answers HTTP 200 with it, so it
// is read whatever the status line says, #389), then a status that is not 200
// without one.
func checkAnswer(data []byte, status int) error {
	if !json.Valid(data) {
		return &usage.Error{Code: usage.CodeUnavailable, Message: invalidJSON}
	}
	var response envelope
	_ = json.Unmarshal(data, &response) // only the fields above matter; the shape is mapResponse's
	if failed := response.failed(); failed != nil {
		return failed
	}
	if status != http.StatusOK {
		return &usage.Error{Code: usage.CodeUnavailable, Message: "GLM: z.ai answered HTTP " + strconv.Itoa(status)}
	}
	return nil
}

const invalidJSON = "GLM: invalid JSON response from z.ai"

// failed is the error a success false states, or nil.
func (e envelope) failed() *usage.Error {
	if e.Success != nil && !*e.Success {
		return failure(e.Code)
	}
	return nil
}

// mapResponse maps a successful answer: the windows to quota windows (unknown
// entries ignored, none recognized → format drift with the shape of the whole
// document).
func mapResponse(data []byte) (usage.Usage, error) {
	var decoded any
	if err := json.Unmarshal(data, &decoded); err != nil {
		return usage.Usage{}, &usage.Error{Code: usage.CodeUnavailable, Message: invalidJSON}
	}
	var response envelope
	if err := json.Unmarshal(data, &response); err != nil {
		return usage.Usage{}, drift(decoded)
	}
	if failed := response.failed(); failed != nil {
		return usage.Usage{}, failed
	}
	if response.Data == nil {
		return usage.Usage{}, drift(decoded)
	}
	result := usage.Usage{}
	if response.Data.Level != "" {
		level := response.Data.Level
		result.PlanTier = &level
	}
	for _, raw := range response.Data.Limits {
		var entry limitEntry
		if json.Unmarshal(raw, &entry) != nil {
			continue
		}
		window, ok := mapWindow(&entry)
		if !ok || hasWindow(result.QuotaWindows, window.ID) {
			continue
		}
		result.QuotaWindows = append(result.QuotaWindows, window)
	}
	if len(result.QuotaWindows) == 0 {
		return usage.Usage{}, drift(decoded)
	}
	return result, nil
}

func drift(decoded any) *usage.Error {
	return &usage.Error{Code: usage.CodeFormatDrift, Message: "GLM: no quota window recognized in the response", Endpoint: EndpointLabel, Shape: usage.ExtractShape(decoded)}
}

// failure: the code says the state; z.ai's text is not forwarded (it could
// echo what it was sent).
func failure(code *int) *usage.Error {
	if code != nil {
		switch *code {
		case codeTokenRejected:
			return &usage.Error{Code: usage.CodeSignedOut, Reason: ReasonTokenRejected, Message: "GLM: z.ai rejected the API key (code 401), reconnect the account"}
		case codeNoCredentials:
			return &usage.Error{Code: usage.CodeSignedOut, Reason: ReasonNotConnected, Message: "GLM: z.ai received no API key (code 1001), reconnect the account"}
		}
		return &usage.Error{Code: usage.CodeUnavailable, Message: "GLM: z.ai answered with code " + strconv.Itoa(*code)}
	}
	return &usage.Error{Code: usage.CodeUnavailable, Message: "GLM: z.ai did not answer the usage"}
}

// mapWindow: (type, unit, number) → window, never by position (#389):
// CREDIT_LIMIT (3, 5) is the 5-hour credits window, (6, 1) the weekly one.
// currentValue is used, usage the total (nil when absent), nextResetTime the
// reset in milliseconds. A negative value is not a window: skipping every
// entry is a drift, never a silent number.
func mapWindow(e *limitEntry) (usage.QuotaWindow, bool) {
	if e.Type != "CREDIT_LIMIT" || e.Unit == nil || e.Number == nil || e.CurrentValue == nil || *e.CurrentValue < 0 ||
		(e.Usage != nil && *e.Usage < 0) {
		return usage.QuotaWindow{}, false
	}
	var period usage.PeriodType
	var length float64
	var id, label string
	switch {
	case *e.Unit == 3 && *e.Number == 5:
		period, length, id, label = usage.PeriodRollingHours, 5, "glm-5h", "5-hour credits"
	case *e.Unit == 6 && *e.Number == 1:
		period, length, id, label = usage.PeriodRollingDays, 7, "glm-7d", "Weekly credits"
	default:
		return usage.QuotaWindow{}, false
	}
	window := usage.QuotaWindow{ID: id, Label: label, PeriodType: period, PeriodLength: &length, Unit: usage.UnitCount, Used: *e.CurrentValue}
	if e.Usage != nil {
		total := *e.Usage
		window.Total = &total
	}
	if e.NextResetTime != nil && *e.NextResetTime > 0 && *e.NextResetTime < maxResetMillis && !math.IsNaN(*e.NextResetTime) {
		reset := time.UnixMilli(int64(*e.NextResetTime)).UTC()
		window.ResetsAt = &reset
	}
	return window, true
}

func hasWindow(windows []usage.QuotaWindow, id string) bool {
	for _, w := range windows {
		if w.ID == id {
			return true
		}
	}
	return false
}
