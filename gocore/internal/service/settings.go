package service

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net/http"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/suppressio/aipermiler/gocore/internal/github"
	"github.com/suppressio/aipermiler/gocore/internal/pacing/history"
	"github.com/suppressio/aipermiler/gocore/internal/secrets"
	"github.com/suppressio/aipermiler/gocore/internal/store"
	"github.com/suppressio/aipermiler/gocore/internal/usage"
)

const (
	// maxSettingsBody bounds PUT /api/v1/settings: a few accounts are a few KiB.
	maxSettingsBody = 256 << 10
	// reasonInvalidSettings tells a rejected settings document from the other
	// usage errors.
	reasonInvalidSettings = "invalid_settings"
	minRefreshMinutes     = 5 // policy.FastRefresh: a shorter interval reads no sooner
	maxRefreshMinutes     = 24 * 60
	maxRetentionDays      = 3650
)

// settingsDocument is GET and PUT /api/v1/settings: the store's settings and
// every account's settings, never its history, last read or any secret (the
// Copilot token and the GLM and Mistral plan keys are in the keyring,
// #179, #390, HYP#525).
type settingsDocument struct {
	SchemaVersion int               `json:"schemaVersion"`
	Settings      store.Settings    `json:"settings"`
	Accounts      []accountSettings `json:"accounts"`
}

// accountSettings is the editable part of a store.Account. Host, Scope,
// ManualQuota and AuthMethod are Copilot's, BinaryPath Claude's and Codex's,
// LocalInsights Claude's; GLM and Mistral accounts have the common fields only.
type accountSettings struct {
	ID          string           `json:"id"`
	Provider    string           `json:"provider"`
	Label       string           `json:"label"`
	Enabled     bool             `json:"enabled"`
	RenewalDay  int              `json:"renewalDay"`
	Schedule    scheduleSettings `json:"schedule"`
	Host        string           `json:"host,omitempty"`
	Scope       string           `json:"scope,omitempty"`
	ManualQuota float64          `json:"manualQuota,omitempty"`
	BinaryPath  *string          `json:"binaryPath,omitempty"`
	// LocalInsights and AuthMethod are additive in v1 (#336).
	LocalInsights bool   `json:"localInsights,omitempty"`
	AuthMethod    string `json:"authMethod,omitempty"`
	// Offers are the manual offers entered by hand (#358, #545), omitted
	// when empty.
	Offers offerList `json:"offers,omitempty"`
}

// offerList decodes its offers one by one, so a wrong-typed field reports the
// documented accounts[i].offers[j].field path, not the decoder's offers.j.field.
type offerList []usage.Offer

// offerPathError is a rejected offer with the field path relative to the
// account (offers, offers[j] or offers[j].field) and why.
type offerPathError struct{ path, problem string }

func (e *offerPathError) Error() string { return e.path + ": " + e.problem }

// offerTypeName names a JSON type for the error message.
func offerTypeName(t reflect.Type) string {
	return "JSON " + t.String()
}

// wireOffer is one offer on the wire: the dates are strings, parsed here so
// that a string that is not an RFC 3339 date reports offers[j].startsAt (or
// endsAt) instead of a generic malformed offer.
type wireOffer struct {
	Label    string            `json:"label"`
	Factor   float64           `json:"factor"`
	UpTo     bool              `json:"upTo"`
	Windows  []string          `json:"windows"`
	StartsAt *string           `json:"startsAt"`
	EndsAt   *string           `json:"endsAt"`
	Source   usage.OfferSource `json:"source"`
}

// offerAt parses one wire offer's date field, reporting offers[j].<field>.
func offerAt(j int, field string, value *string) (*time.Time, error) {
	if value == nil {
		return nil, nil
	}
	parsed, err := time.Parse(time.RFC3339, *value)
	if err != nil {
		return nil, &offerPathError{fmt.Sprintf("offers[%d].%s", j, field), "must be an RFC 3339 date or null"}
	}
	return &parsed, nil
}

// UnmarshalJSON decodes one offer at a time and reports a malformed one as an
// offerPathError.
func (l *offerList) UnmarshalJSON(data []byte) error {
	var raws []json.RawMessage
	if err := json.Unmarshal(data, &raws); err != nil {
		var typeErr *json.UnmarshalTypeError
		if errors.As(err, &typeErr) {
			return &offerPathError{"offers", "must be a JSON array"}
		}
		return err
	}
	out := make([]usage.Offer, 0, len(raws))
	for j, raw := range raws {
		var wire wireOffer
		if err := json.Unmarshal(raw, &wire); err != nil {
			var typeErr *json.UnmarshalTypeError
			if errors.As(err, &typeErr) && typeErr.Field != "" {
				return &offerPathError{fmt.Sprintf("offers[%d].%s", j, typeErr.Field), "must be a " + offerTypeName(typeErr.Type)}
			}
			return &offerPathError{fmt.Sprintf("offers[%d]", j), "must be a JSON object"}
		}
		startsAt, err := offerAt(j, "startsAt", wire.StartsAt)
		if err != nil {
			return err
		}
		endsAt, err := offerAt(j, "endsAt", wire.EndsAt)
		if err != nil {
			return err
		}
		out = append(out, usage.Offer{
			Label: wire.Label, Factor: wire.Factor, UpTo: wire.UpTo, Windows: wire.Windows,
			StartsAt: startsAt, EndsAt: endsAt, Source: wire.Source,
		})
	}
	*l = out
	return nil
}

const (
	// maxOffers bounds one account's manual offers (#545).
	maxOffers = 20
	// maxOfferLabel is the longest label of a manual offer, in characters.
	maxOfferLabel = 60
	// maxOfferFactor is the largest factor of a manual offer.
	maxOfferFactor = 100
)

// scheduleSettings is store.Schedule with a slice, so a wrong number of days
// is seen instead of padded or cut by the decoder.
type scheduleSettings struct {
	Enabled     bool      `json:"enabled"`
	Days        []float64 `json:"days"`
	HoursPerDay float64   `json:"hoursPerDay"`
}

// settingsRequest is a PUT body: pointers tell a missing field from a zero.
// Accounts is decoded element by element so a wrong-typed field reports the
// documented accounts[i].field path, not the decoder's accounts.field or
// accounts.1.field (#365).
type settingsRequest struct {
	SchemaVersion *int               `json:"schemaVersion"`
	Settings      *store.Settings    `json:"settings"`
	Accounts      *[]accountSettings `json:"accounts"`
}

// rawSettingsRequest is the wire shape: accounts as raw messages, decoded one
// at a time by decodeSettings.
type rawSettingsRequest struct {
	SchemaVersion *int               `json:"schemaVersion"`
	Settings      *store.Settings    `json:"settings"`
	Accounts      *[]json.RawMessage `json:"accounts"`
}

// invalidSettings is a rejected document: the field (a JSON path) and why.
type invalidSettings struct{ field, problem string }

func (e *invalidSettings) Error() string { return e.field + ": " + e.problem }

func invalid(field, format string, args ...any) *invalidSettings {
	return &invalidSettings{field, fmt.Sprintf(format, args...)}
}

// settingsAPI reads and writes the settings through the store, whose one
// writer is the service (#146), and tells the loop which accounts' reads
// changed (#284).
type settingsAPI struct {
	store    *store.Store
	loop     Loop
	accounts AccountCommands // deletes the token of a removed Copilot, GLM or Mistral account
	logger   *slog.Logger
}

func (a settingsAPI) register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/settings", a.get)
	mux.HandleFunc("PUT /api/v1/settings", a.put)
}

func (a settingsAPI) get(w http.ResponseWriter, _ *http.Request) {
	writeSettings(w, a.store.Snapshot())
}

// put replaces the settings and the account list with the body's, all or
// nothing. Accounts keep their history and last read by id. Accounts added,
// removed, enabled, disabled or read differently go to Loop.Changed once the
// change is committed: the loop forgets them and reads them at once.
func (a settingsAPI) put(w http.ResponseWriter, r *http.Request) {
	req, err := decodeSettings(http.MaxBytesReader(w, r.Body, maxSettingsBody))
	if err != nil {
		status := http.StatusBadRequest
		if errors.Is(err, errBodyTooLarge) {
			status = http.StatusRequestEntityTooLarge
		}
		writeInvalidSettings(w, status, err.Error())
		return
	}
	var changed []string
	var removed []store.Account
	err = a.store.Update(func(s *store.State) error {
		accounts, err := applyAccounts(s.Accounts, *req.Accounts)
		if err != nil {
			return err
		}
		changed = changedAccounts(s.Accounts, accounts)
		removed = removedTokenAccounts(s.Accounts, accounts)
		next := *req.Settings
		if next.Notifications == "" {
			// An app older than HYP#68 does not know the level: keep it.
			next.Notifications = s.Settings.Notifications
		}
		s.Settings = next
		s.Accounts = accounts
		return nil
	})
	var bad *invalidSettings
	switch {
	case errors.As(err, &bad):
		writeInvalidSettings(w, http.StatusBadRequest, bad.Error())
		return
	case err != nil && !errors.Is(err, store.ErrNotSynced): // ErrNotSynced is committed
		writeUnavailable(w, "Cannot save the settings: "+err.Error())
		return
	}
	if len(changed) > 0 {
		a.loop.Changed(changed...)
	}
	deleteRemovedTokens(r.Context(), a.accounts, a.logger, removed)
	writeSettings(w, a.store.Snapshot())
}

// removedTokenAccounts are the accounts with a keyring entry (Copilot, GLM,
// Mistral) of before that after no longer has: their token goes with them.
func removedTokenAccounts(before, after []store.Account) []store.Account {
	var removed []store.Account
	for _, a := range before {
		if (a.Provider == "copilot" || a.Provider == "glm" || a.Provider == "mistral") && !slices.ContainsFunc(after, func(b store.Account) bool { return b.ID == a.ID }) {
			removed = append(removed, a)
		}
	}
	return removed
}

var errBodyTooLarge = &invalidSettings{"body", fmt.Sprintf("over %d KiB", maxSettingsBody>>10)}

// decodeSettings reads one JSON object and checks every field that does not
// depend on the store. Unknown fields are ignored (additive changes). Accounts
// are decoded element by element so a wrong-typed field reports the documented
// accounts[i].field path (#365).
func decodeSettings(body io.Reader) (settingsRequest, error) {
	var raw rawSettingsRequest
	dec := json.NewDecoder(body)
	err := dec.Decode(&raw)
	if err == nil {
		if _, tokErr := dec.Token(); !errors.Is(tokErr, io.EOF) {
			err = errors.New("trailing data")
		}
	}
	var tooLarge *http.MaxBytesError
	var typeErr *json.UnmarshalTypeError
	switch {
	case errors.As(err, &tooLarge):
		return settingsRequest{}, errBodyTooLarge
	case errors.As(err, &typeErr) && typeErr.Field != "":
		return settingsRequest{}, invalid(typeErr.Field, "must be a JSON %s", typeErr.Type)
	case err != nil:
		return settingsRequest{}, invalid("body", "must be one JSON settings document")
	}
	if raw.SchemaVersion == nil || *raw.SchemaVersion != usage.SchemaVersion {
		return settingsRequest{}, invalid("schemaVersion", "must be %d", usage.SchemaVersion)
	}
	if raw.Settings == nil {
		return settingsRequest{}, invalid("settings", "required")
	}
	if raw.Accounts == nil {
		return settingsRequest{}, invalid("accounts", "required")
	}
	if err := checkSettings(*raw.Settings); err != nil {
		return settingsRequest{}, err
	}
	req := settingsRequest{SchemaVersion: raw.SchemaVersion, Settings: raw.Settings}
	accounts := make([]accountSettings, 0, len(*raw.Accounts))
	seen := map[string]bool{}
	insights := false
	for i, rawAccount := range *raw.Accounts {
		var account accountSettings
		if err := json.Unmarshal(rawAccount, &account); err != nil {
			var typeErr *json.UnmarshalTypeError
			var offerErr *offerPathError
			switch {
			case errors.As(err, &typeErr) && typeErr.Field != "":
				return req, invalid(fmt.Sprintf("accounts[%d].%s", i, typeErr.Field), "must be a JSON %s", typeErr.Type)
			case errors.As(err, &offerErr):
				return req, invalid(fmt.Sprintf("accounts[%d].%s", i, offerErr.path), "%s", offerErr.problem)
			}
			return req, invalid(fmt.Sprintf("accounts[%d]", i), "must be a JSON object")
		}
		if err := checkAccount(fmt.Sprintf("accounts[%d]", i), &account); err != nil {
			return req, err
		}
		if seen[account.ID] {
			return req, invalid(fmt.Sprintf("accounts[%d].id", i), "%q appears twice", account.ID)
		}
		seen[account.ID] = true
		if account.LocalInsights && insights {
			return req, invalid(fmt.Sprintf("accounts[%d].localInsights", i), "only one claude account can count local insights")
		}
		insights = insights || account.LocalInsights
		accounts = append(accounts, account)
	}
	req.Accounts = &accounts
	return req, nil
}

func checkSettings(s store.Settings) error {
	switch {
	case s.RefreshIntervalMinutes < minRefreshMinutes || s.RefreshIntervalMinutes > maxRefreshMinutes:
		return invalid("settings.refreshIntervalMinutes", "must be %d-%d", minRefreshMinutes, maxRefreshMinutes)
	case s.RetentionDays < 1 || s.RetentionDays > maxRetentionDays:
		return invalid("settings.retentionDays", "must be 1-%d", maxRetentionDays)
	case s.NotificationThresholdPercent < 1 || s.NotificationThresholdPercent > 100:
		return invalid("settings.notificationThresholdPercent", "must be 1-100")
	case s.Notifications != "" && s.Notifications != store.NotificationsOff &&
		s.Notifications != store.NotificationsExcess && s.Notifications != store.NotificationsAll:
		return invalid("settings.notifications", "must be off, excess or all")
	}
	return nil
}

// checkAccount validates one account and normalizes it in place: the host as
// github.NormalizeHost gives it, an empty binary path as none.
func checkAccount(path string, a *accountSettings) error {
	field := func(name string) string { return path + "." + name }
	if !secrets.ValidAccount(a.ID) {
		return invalid(field("id"), "must be 1-128 letters, digits, '.', '_' or '-'")
	}
	copilot := a.Provider == "copilot"
	switch a.Provider {
	case "claude", "codex", "copilot", "glm", "mistral":
	default:
		return invalid(field("provider"), "must be claude, codex, copilot, glm or mistral")
	}
	if a.RenewalDay < 0 || a.RenewalDay > 31 {
		return invalid(field("renewalDay"), "must be 0 (none) or 1-31")
	}
	if len(a.Schedule.Days) != 7 {
		return invalid(field("schedule.days"), "must have 7 weights, Sunday first")
	}
	for _, d := range a.Schedule.Days {
		if d != 0 && d != 0.5 && d != 1 {
			return invalid(field("schedule.days"), "weights must be 0, 0.5 or 1")
		}
	}
	if a.Schedule.HoursPerDay <= 0 || a.Schedule.HoursPerDay > 24 {
		return invalid(field("schedule.hoursPerDay"), "must be over 0 and at most 24")
	}
	if a.Host != "" {
		host := github.NormalizeHost(a.Host)
		if !copilot || host == "" {
			return invalid(field("host"), "must be github.com or <tenant>.ghe.com, on copilot accounts only")
		}
		a.Host = host
	}
	if a.Scope != "" && (!copilot || (a.Scope != "personal" && a.Scope != "organization")) {
		return invalid(field("scope"), "must be personal or organization, on copilot accounts only")
	}
	if a.ManualQuota != 0 && (!copilot || a.ManualQuota < 0) {
		return invalid(field("manualQuota"), "must be 0 or more, on copilot accounts only")
	}
	if a.LocalInsights && a.Provider != "claude" {
		return invalid(field("localInsights"), "only on claude accounts")
	}
	if a.AuthMethod != "" && (!copilot || (a.AuthMethod != "pat" && a.AuthMethod != "oauth")) {
		return invalid(field("authMethod"), "must be pat or oauth, on copilot accounts only")
	}
	if a.BinaryPath != nil && *a.BinaryPath == "" {
		a.BinaryPath = nil
	}
	if a.BinaryPath != nil && ((a.Provider != "claude" && a.Provider != "codex") || !filepath.IsAbs(*a.BinaryPath)) {
		return invalid(field("binaryPath"), "must be an absolute path, on claude and codex accounts only")
	}
	if err := checkOffers(field, a.Offers); err != nil {
		return err
	}
	return nil
}

// checkOffers validates an account's manual offers in place (#545): the source
// is always "manual", the factor finite and over 0 up to 100, the label 1-60
// characters after trimming, at least one window id, the end after the start when
// both are set, at most 20 offers.
func checkOffers(field func(string) string, offers offerList) error {
	if len(offers) > maxOffers {
		return invalid(field("offers"), "at most %d offers", maxOffers)
	}
	for j := range offers {
		offer := &offers[j]
		at := fmt.Sprintf("offers[%d]", j)
		if offer.Source != usage.OfferManual {
			return invalid(field(at+".source"), "must be %q", usage.OfferManual)
		}
		if math.IsNaN(offer.Factor) || math.IsInf(offer.Factor, 0) || offer.Factor <= 0 || offer.Factor > maxOfferFactor {
			return invalid(field(at+".factor"), "must be a finite number over 0 and at most %d", maxOfferFactor)
		}
		label := strings.TrimSpace(offer.Label)
		if label == "" || utf8.RuneCountInString(label) > maxOfferLabel {
			return invalid(field(at+".label"), "must be 1-%d characters", maxOfferLabel)
		}
		offer.Label = label
		if len(offer.Windows) == 0 {
			return invalid(field(at+".windows"), "at least one window id")
		}
		if slices.Contains(offer.Windows, "") {
			return invalid(field(at+".windows"), "window ids must be non-empty")
		}
		if offer.StartsAt != nil && offer.EndsAt != nil && !offer.EndsAt.After(*offer.StartsAt) {
			return invalid(field(at+".endsAt"), "must be after startsAt")
		}
	}
	return nil
}

// applyAccounts builds the new account list: each account keeps its history
// and last read by id. An existing id cannot change provider: its history
// would be read as another provider's.
func applyAccounts(current []store.Account, next []accountSettings) ([]store.Account, error) {
	byID := map[string]store.Account{}
	for _, a := range current {
		byID[a.ID] = a
	}
	out := make([]store.Account, 0, len(next))
	for i, n := range next {
		account := store.Account{History: map[string]history.State{}}
		if old, ok := byID[n.ID]; ok {
			if old.Provider != n.Provider {
				return nil, invalid(fmt.Sprintf("accounts[%d].provider", i),
					"account %q is a %s account: remove it and add a new one", n.ID, old.Provider)
			}
			account = old
		}
		account.ID, account.Provider, account.Label, account.Enabled = n.ID, n.Provider, n.Label, n.Enabled
		account.RenewalDay = n.RenewalDay
		account.Schedule = store.Schedule{Enabled: n.Schedule.Enabled, HoursPerDay: n.Schedule.HoursPerDay}
		copy(account.Schedule.Days[:], n.Schedule.Days)
		account.Host, account.Scope, account.ManualQuota, account.BinaryPath = n.Host, n.Scope, n.ManualQuota, n.BinaryPath
		account.LocalInsights, account.AuthMethod = n.LocalInsights, n.AuthMethod
		account.Offers = []usage.Offer(n.Offers)
		out = append(out, account)
	}
	return out, nil
}

// changedAccounts are the ids, sorted, of the accounts added, removed,
// enabled, disabled or read differently (store.Account.ReadsLike). A label,
// schedule or renewal day does not change a read.
func changedAccounts(before, after []store.Account) []string {
	old := map[string]store.Account{}
	for _, a := range before {
		old[a.ID] = a
	}
	var changed []string
	for _, a := range after {
		prev, ok := old[a.ID]
		if !ok || prev.Enabled != a.Enabled || !prev.ReadsLike(a) {
			changed = append(changed, a.ID)
		}
		delete(old, a.ID)
	}
	for id := range old {
		changed = append(changed, id)
	}
	slices.Sort(changed)
	return changed
}

func writeSettings(w http.ResponseWriter, s store.State) {
	doc := settingsDocument{SchemaVersion: usage.SchemaVersion, Settings: s.Settings, Accounts: make([]accountSettings, 0, len(s.Accounts))}
	if doc.Settings.Notifications == "" {
		doc.Settings.Notifications = store.NotificationsAll // a state built without the level
	}
	for _, a := range s.Accounts {
		binary := a.BinaryPath
		if binary != nil && *binary == "" {
			binary = nil
		}
		doc.Accounts = append(doc.Accounts, accountSettings{
			ID: a.ID, Provider: a.Provider, Label: a.Label, Enabled: a.Enabled, RenewalDay: a.RenewalDay,
			Schedule: scheduleSettings{Enabled: a.Schedule.Enabled, Days: a.Schedule.Days[:], HoursPerDay: a.Schedule.HoursPerDay},
			Host:     a.Host, Scope: a.Scope, ManualQuota: a.ManualQuota, BinaryPath: binary,
			LocalInsights: a.LocalInsights, AuthMethod: a.AuthMethod, Offers: offerList(a.Offers),
		})
	}
	data, _ := json.Marshal(doc) // plain data: cannot fail
	writeDocument(w, http.StatusOK, append(data, '\n'))
}

func writeInvalidSettings(w http.ResponseWriter, status int, message string) {
	var buf bytes.Buffer
	_ = usage.WriteError(&buf, "", &usage.Error{Code: usage.CodeUsage, Message: message, Reason: reasonInvalidSettings})
	writeDocument(w, status, buf.Bytes())
}
