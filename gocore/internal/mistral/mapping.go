package mistral

import (
	"encoding/json"
	"errors"
	"math"
	"slices"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/usage"
)

// Endpoint labels used by usage errors and the raw diagnostic document.
const (
	SubscriptionEndpoint = "GET api.mistral.ai/v1/billing/subscription"
	BudgetEndpoint       = "GET api.mistral.ai/v1/billing/budget"
	EndpointLabel        = SubscriptionEndpoint + " + " + BudgetEndpoint
)

var errInvalidShape = errors.New("invalid Mistral billing response shape")

// subscriptionResponse declares the documented fields. PlanName is required;
// the other fields are optional for compatibility with older Billing answers.
type subscriptionResponse struct {
	Enterprise      *bool   `json:"enterprise"`
	PaygEnabled     *bool   `json:"payg_enabled"`
	PlanName        *string `json:"plan_name"`
	VibePaygEnabled *bool   `json:"vibe_payg_enabled"`
}

func (s *subscriptionResponse) UnmarshalJSON(data []byte) error {
	type plain subscriptionResponse
	if err := allowFields(data, "enterprise", "payg_enabled", "plan_name", "vibe_payg_enabled"); err != nil {
		return err
	}
	return json.Unmarshal(data, (*plain)(s))
}

// budgetResponse is the whole /billing/budget answer. Merged is optional and
// defaults to false, as documented.
type budgetResponse struct {
	API    *budgetDetail `json:"api_budget"`
	Vibe   *budgetDetail `json:"vibe_budget"`
	Merged *bool         `json:"merged"`
	// Legacy top-level aliases of api_budget: optional, validated when present
	// and never mapped as an independent quota.
	Currency        *string    `json:"currency"`
	InitialBudget   *float64   `json:"initial_budget"`
	ResetAt         *time.Time `json:"reset_at"`
	UsagePercentage *float64   `json:"usage_percentage"`

	currencyPresent        bool
	initialBudgetPresent   bool
	resetAtPresent         bool
	usagePercentagePresent bool
}

func (b *budgetResponse) UnmarshalJSON(data []byte) error {
	type plain budgetResponse
	if err := allowFields(data, "api_budget", "vibe_budget", "merged", "currency", "initial_budget", "reset_at", "usage_percentage"); err != nil {
		return err
	}
	if err := json.Unmarshal(data, (*plain)(b)); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	_, b.currencyPresent = fields["currency"]
	_, b.initialBudgetPresent = fields["initial_budget"]
	_, b.resetAtPresent = fields["reset_at"]
	_, b.usagePercentagePresent = fields["usage_percentage"]
	return nil
}

// budgetDetail declares stable fields and the deprecated/optional fields that
// are consciously ignored. InitialBudget must not be used as a quota total.
type budgetDetail struct {
	Currency        *string        `json:"currency"`
	Included        *bool          `json:"included"`
	InitialBudget   *float64       `json:"initial_budget"`
	PaygEnabled     *bool          `json:"payg_enabled"`
	ResetAt         *time.Time     `json:"reset_at"`
	UsagePercentage *float64       `json:"usage_percentage"`
	Windows         []budgetWindow `json:"windows"`
}

func (b *budgetDetail) UnmarshalJSON(data []byte) error {
	type plain budgetDetail
	if err := allowFields(data, "currency", "included", "initial_budget", "payg_enabled", "reset_at", "usage_percentage", "windows"); err != nil {
		return err
	}
	return json.Unmarshal(data, (*plain)(b))
}

// budgetWindow declares the stable fields plus Amount and Used, deprecated and
// known-ignored. ResetsAt is required by the schema but nullable: null means
// that the window starts with the next request.
type budgetWindow struct {
	Amount          *float64   `json:"amount"`
	CountsFor       *string    `json:"counts_for"`
	Included        *bool      `json:"included"`
	Name            *string    `json:"name"`
	ResetsAt        *time.Time `json:"resets_at"`
	UsagePercentage *float64   `json:"usage_percentage"`
	Used            *float64   `json:"used"`
}

func (b *budgetWindow) UnmarshalJSON(data []byte) error {
	type plain budgetWindow
	if err := allowFields(data, "amount", "counts_for", "included", "name", "resets_at", "usage_percentage", "used"); err != nil {
		return err
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	if _, present := fields["resets_at"]; !present {
		return errInvalidShape
	}
	return json.Unmarshal(data, (*plain)(b))
}

// allowFields rejects additions instead of silently dropping unknown quota
// data. Every field above is therefore required, optional or known-ignored.
func allowFields(data []byte, allowed ...string) error {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(data, &fields); err != nil {
		return err
	}
	for name := range fields {
		if !slices.Contains(allowed, name) {
			return errInvalidShape
		}
	}
	return nil
}

func mapResponse(subscriptionData, budgetData []byte) (usage.Usage, error) {
	var subscription subscriptionResponse
	if err := json.Unmarshal(subscriptionData, &subscription); err != nil || subscription.PlanName == nil || *subscription.PlanName == "" {
		return usage.Usage{}, drift(subscriptionData, SubscriptionEndpoint)
	}
	var budget budgetResponse
	if err := json.Unmarshal(budgetData, &budget); err != nil || budget.API == nil || budget.Vibe == nil {
		return usage.Usage{}, drift(budgetData, BudgetEndpoint)
	}
	if !validRootAlias(&budget) {
		return usage.Usage{}, drift(budgetData, BudgetEndpoint)
	}
	result := usage.Usage{PlanTier: subscription.PlanName, QuotaWindows: []usage.QuotaWindow{}}
	merged := budget.Merged != nil && *budget.Merged
	if merged {
		// Both sides describe the same budget. Map both to validate them, then
		// keep one only; their deprecated amounts never take part in mapping.
		windows, err := mapDetail(budget.API, "mistral-merged", "Merged API + Vibe (monthly)", "Merged", true)
		if err != nil {
			return usage.Usage{}, drift(budgetData, BudgetEndpoint)
		}
		other, err := mapDetail(budget.Vibe, "mistral-merged", "Merged API + Vibe (monthly)", "Merged", true)
		if err != nil || !equalWindows(windows, other) {
			return usage.Usage{}, drift(budgetData, BudgetEndpoint)
		}
		result.QuotaWindows = windows
		return result, nil
	}
	apiWindows, err := mapDetail(budget.API, "mistral-api", "API (monthly)", "API", false)
	if err != nil {
		return usage.Usage{}, drift(budgetData, BudgetEndpoint)
	}
	vibeWindows, err := mapDetail(budget.Vibe, "mistral-vibe", "Vibe (monthly)", "Vibe", true)
	if err != nil {
		return usage.Usage{}, drift(budgetData, BudgetEndpoint)
	}
	apiWindows = append(apiWindows, vibeWindows...)
	result.QuotaWindows = apiWindows
	return result, nil
}

// mapDetail maps one root month and its inner windows. The root month is the
// budget itself; a nested month/member_month is not emitted a second time.
func mapDetail(detail *budgetDetail, prefix, monthLabel, innerLabel string, allowInner bool) ([]usage.QuotaWindow, error) {
	if detail.Included == nil || detail.UsagePercentage == nil || detail.ResetAt == nil || !validPercentage(*detail.UsagePercentage) {
		return nil, errInvalidShape
	}
	windows := []usage.QuotaWindow{}
	for _, entry := range detail.Windows {
		window, include, err := mapWindow(entry, prefix, innerLabel, allowInner)
		if err != nil {
			return nil, err
		}
		if include && !hasWindow(windows, window.ID) {
			windows = append(windows, window)
		}
	}
	if !*detail.Included {
		return []usage.QuotaWindow{}, nil
	}
	length := 1.0
	total := 100.0
	month := usage.QuotaWindow{ID: prefix + "-month", Label: monthLabel, PeriodType: usage.PeriodBillingCycle,
		PeriodLength: &length, Unit: usage.UnitPercentage, Used: *detail.UsagePercentage, Total: &total, ResetsAt: detail.ResetAt}
	return append([]usage.QuotaWindow{month}, windows...), nil
}

func mapWindow(entry budgetWindow, prefix, innerLabel string, allowInner bool) (usage.QuotaWindow, bool, error) {
	if entry.Name == nil || entry.CountsFor == nil || entry.Included == nil || entry.UsagePercentage == nil || !validPercentage(*entry.UsagePercentage) {
		return usage.QuotaWindow{}, false, errInvalidShape
	}
	if *entry.Name == "month" || *entry.Name == "member_month" {
		// The root already represents month; member_month belongs to seat
		// administration, which is outside this personal-provider scope.
		return usage.QuotaWindow{}, false, nil
	}
	if *entry.Name != "week" && *entry.Name != "5h" {
		return usage.QuotaWindow{}, false, errInvalidShape
	}
	if !allowInner {
		return usage.QuotaWindow{}, false, errInvalidShape
	}
	if *entry.CountsFor == "customer" {
		// Organization aggregates are not the caller's personal quota.
		return usage.QuotaWindow{}, false, nil
	}
	if *entry.CountsFor != "user" && *entry.CountsFor != "member" {
		return usage.QuotaWindow{}, false, errInvalidShape
	}
	if !*entry.Included || entry.ResetsAt == nil {
		// A null reset marks a window that starts with the next request. The
		// confirmed approach omits it until Mistral supplies the reset.
		return usage.QuotaWindow{}, false, nil
	}
	scope, labelScope := "", ""
	if *entry.CountsFor == "member" {
		scope, labelScope = "-member", " (member)"
	}
	name, label, period, length := "", "", usage.PeriodRollingDays, 7.0
	if *entry.Name == "week" {
		name, label = "week", " weekly"
	} else {
		name, label, period, length = "5h", " 5-hour", usage.PeriodRollingHours, 5.0
	}
	total := 100.0
	return usage.QuotaWindow{ID: prefix + scope + "-" + name, Label: innerLabel + label + labelScope,
		PeriodType: period, PeriodLength: &length, Unit: usage.UnitPercentage,
		Used: *entry.UsagePercentage, Total: &total, ResetsAt: entry.ResetsAt}, true, nil
}

func validRootAlias(budget *budgetResponse) bool {
	return matchStringAlias(budget.Currency, budget.API.Currency, budget.currencyPresent) &&
		matchFloatAlias(budget.InitialBudget, budget.API.InitialBudget, budget.initialBudgetPresent) &&
		matchTimeAlias(budget.ResetAt, budget.API.ResetAt, budget.resetAtPresent) &&
		matchFloatAlias(budget.UsagePercentage, budget.API.UsagePercentage, budget.usagePercentagePresent)
}

func matchStringAlias(root, api *string, present bool) bool {
	return !present || (root != nil && api != nil && *root == *api)
}

func matchFloatAlias(root, api *float64, present bool) bool {
	return !present || (root != nil && api != nil && *root == *api)
}

func matchTimeAlias(root, api *time.Time, present bool) bool {
	return !present || (root != nil && api != nil && root.Equal(*api))
}

func equalWindows(a, b []usage.QuotaWindow) bool {
	if len(a) != len(b) {
		return false
	}
	for _, left := range a {
		found := false
		for _, right := range b {
			if left.ID == right.ID && left.Label == right.Label && left.PeriodType == right.PeriodType &&
				equalFloat(left.PeriodLength, right.PeriodLength) && left.Unit == right.Unit && left.Used == right.Used &&
				equalFloat(left.Total, right.Total) && equalTime(left.ResetsAt, right.ResetsAt) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

func equalFloat(a, b *float64) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func equalTime(a, b *time.Time) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}

func validPercentage(value float64) bool {
	return value >= 0 && value <= 100 && !math.IsNaN(value) && !math.IsInf(value, 0)
}

func hasWindow(windows []usage.QuotaWindow, id string) bool {
	return slices.ContainsFunc(windows, func(window usage.QuotaWindow) bool { return window.ID == id })
}

func drift(data []byte, endpoint string) *usage.Error {
	var decoded any
	if err := json.Unmarshal(data, &decoded); err != nil {
		return &usage.Error{Code: usage.CodeUnavailable, Message: "Mistral: invalid JSON response"}
	}
	return &usage.Error{Code: usage.CodeFormatDrift, Message: "Mistral: unrecognized billing response",
		Endpoint: endpoint, Shape: usage.ExtractShape(decoded)}
}
