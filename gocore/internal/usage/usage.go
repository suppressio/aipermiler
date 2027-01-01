// Package usage defines the transport-neutral provider usage contract.
package usage

import (
	"encoding/json"
	"slices"
	"time"
)

// SchemaVersion changes only for incompatible contract changes.
const SchemaVersion = 1

// PeriodType describes how a quota window resets.
type PeriodType string

// Supported quota period types.
const (
	PeriodRollingHours PeriodType = "rolling-hours"
	PeriodRollingDays  PeriodType = "rolling-days"
	PeriodBillingCycle PeriodType = "billing-cycle"
)

// Unit describes the values reported by a quota window.
type Unit string

// Supported quota units.
const (
	UnitPercentage Unit = "percentage"
	UnitCount      Unit = "count"
)

// QuotaWindow mirrors the TypeScript QuotaWindow; nullable fields stay present.
// A window whose period is unknown declares billing-cycle with periodLength
// null (#545): it shows its value and is never paced (as budget.hasPacing
// reads it).
type QuotaWindow struct {
	ID           string     `json:"id"`
	Label        string     `json:"label"`
	PeriodType   PeriodType `json:"periodType"`
	PeriodLength *float64   `json:"periodLength"`
	Unit         Unit       `json:"unit"`
	Used         float64    `json:"used"`
	Total        *float64   `json:"total"`
	ResetsAt     *time.Time `json:"-"`
}

// MarshalJSON normalizes reset dates to UTC at second precision.
func (q QuotaWindow) MarshalJSON() ([]byte, error) {
	type fields QuotaWindow
	return json.Marshal(struct {
		fields
		ResetsAt *string `json:"resetsAt"`
	}{fields: fields(q), ResetsAt: isoTime(q.ResetsAt)})
}

// OfferSource is where an offer comes from.
type OfferSource string

// The sources of an offer: the provider's read or the user's manual entry.
const (
	OfferProvider OfferSource = "provider"
	OfferManual   OfferSource = "manual"
)

// Offer is a quota multiplier in force over some windows for a time span
// (#358, #545): with factor 2 the same work moves the percentage half as fast.
// StartsAt is inclusive, EndsAt exclusive; a nil bound is unbounded. UpTo
// marks a provider's "up to N" (it counts as N). Windows are window ids.
type Offer struct {
	Label    string      `json:"label"`
	Factor   float64     `json:"factor"`
	UpTo     bool        `json:"upTo"`
	Windows  []string    `json:"windows"`
	StartsAt *time.Time  `json:"startsAt"`
	EndsAt   *time.Time  `json:"endsAt"`
	Source   OfferSource `json:"source"`
}

// MarshalJSON normalizes the bounds to UTC at second precision, keeping the
// field order of the contract (label, factor, upTo, windows, startsAt, endsAt,
// source).
func (o Offer) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		Label    string      `json:"label"`
		Factor   float64     `json:"factor"`
		UpTo     bool        `json:"upTo"`
		Windows  []string    `json:"windows"`
		StartsAt *string     `json:"startsAt"`
		EndsAt   *string     `json:"endsAt"`
		Source   OfferSource `json:"source"`
	}{o.Label, o.Factor, o.UpTo, o.Windows, isoTime(o.StartsAt), isoTime(o.EndsAt), o.Source})
}

// OfferAt is the one choice of the offer in force for window windowID at
// instant at (#548): a provider offer wins over a manual one on the same
// window; among the offers in force from the winning source, the largest
// factor wins, and on a tie the one that ends last (no end last of all).
// nil when none is in force. An offer with a non-positive or NaN factor is a
// provider bug and counts as none, so the factor it reports is always over 0.
func OfferAt(provider, manual []Offer, windowID string, at time.Time) *Offer {
	if o := sourceOffer(provider, windowID, at); o != nil {
		return o
	}
	return sourceOffer(manual, windowID, at)
}

// FactorAt answers the one question every later use goes through (#545): the
// factor in force for window windowID at instant at, given the provider's
// and the manual offers — the factor of the offer OfferAt chooses, 1 when
// none is in force.
func FactorAt(provider, manual []Offer, windowID string, at time.Time) float64 {
	if o := OfferAt(provider, manual, windowID, at); o != nil {
		return o.Factor
	}
	return 1
}

// sourceOffer is the chosen offer in force from one source: the largest
// factor, on a tie the one that ends last.
func sourceOffer(offers []Offer, windowID string, at time.Time) *Offer {
	var best *Offer
	for i := range offers {
		o := &offers[i]
		if !inForce(*o, windowID, at) || !(o.Factor > 0) { // NaN fails the test too
			continue
		}
		if best == nil || offerBeats(*o, *best) {
			best = o
		}
	}
	return best
}

// offerBeats reports whether a is the better choice over b: the larger
// factor, then the end that is later.
func offerBeats(a, b Offer) bool {
	if a.Factor != b.Factor {
		return a.Factor > b.Factor
	}
	return endAfter(a.EndsAt, b.EndsAt)
}

// endAfter reports whether a is after b; nil (no end) is after every bound.
func endAfter(a, b *time.Time) bool {
	if a == nil {
		return b != nil
	}
	if b == nil {
		return false
	}
	return a.After(*b)
}

// inForce reports whether the offer covers windowID at instant at: start
// inclusive, end exclusive.
func inForce(o Offer, windowID string, at time.Time) bool {
	if !slices.Contains(o.Windows, windowID) {
		return false
	}
	if o.StartsAt != nil && at.Before(*o.StartsAt) {
		return false
	}
	if o.EndsAt != nil && !at.Before(*o.EndsAt) {
		return false
	}
	return true
}

// StaleInfo explains why a provider returned last known values.
type StaleInfo struct {
	Code    Code   `json:"code"`
	Message string `json:"message"`
	// Reason names a known case inside the code, as Error.Reason. Additive in
	// v1: absent when empty.
	Reason string `json:"reason,omitempty"`
}

// Usage mirrors RawAccountUsage, with stale metadata kept outside its JSON body.
// Offers is the provider's list of quota multipliers, omitted when empty.
type Usage struct {
	PlanTier             *string       `json:"planTier"`
	SubscriptionRenewsAt *time.Time    `json:"-"`
	QuotaWindows         []QuotaWindow `json:"quotaWindows"`
	Offers               []Offer       `json:"offers,omitempty"`
	Stale                *StaleInfo    `json:"-"`
}

// MarshalJSON preserves null fields, encodes absent windows as an empty array
// and omits offers when there are none (so older documents stay byte-identical).
func (u Usage) MarshalJSON() ([]byte, error) {
	windows := u.QuotaWindows
	if windows == nil {
		windows = []QuotaWindow{}
	}
	return json.Marshal(struct {
		PlanTier             *string       `json:"planTier"`
		SubscriptionRenewsAt *string       `json:"subscriptionRenewsAt"`
		QuotaWindows         []QuotaWindow `json:"quotaWindows"`
		Offers               []Offer       `json:"offers,omitempty"`
	}{u.PlanTier, isoTime(u.SubscriptionRenewsAt), windows, u.Offers})
}

func isoTime(value *time.Time) *string {
	if value == nil {
		return nil
	}
	formatted := value.UTC().Format(time.RFC3339)
	return &formatted
}
