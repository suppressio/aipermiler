// Package mistral reads the API and Vibe budgets of a Mistral plan and owns
// the plan's API key in the OS keyring. The key never crosses argv or JSON
// settings documents.
package mistral

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/buildinfo"
	"github.com/suppressio/aipermiler/gocore/internal/secrets"
	"github.com/suppressio/aipermiler/gocore/internal/usage"
)

// DefaultBaseURL is Mistral's API: the key goes nowhere else and redirects are
// not followed.
const DefaultBaseURL = "https://api.mistral.ai/v1"

const (
	subscriptionPath = "/billing/subscription"
	budgetPath       = "/billing/budget"
)

// CallTimeout bounds the two reads of one refresh as one operation.
const CallTimeout = 10 * time.Second

// maxBody bounds each answer: the billing documents are a few KB.
const maxBody = 4 << 20

// Reasons inside the error codes (usage.Error.Reason).
const (
	ReasonNotConnected        = "not_connected"
	ReasonTokenRejected       = "token_rejected"
	ReasonKeyringUnavailable  = "keyring_unavailable"
	ReasonPermissionDenied    = "permission_denied"
	ReasonEndpointUnavailable = "endpoint_unavailable"
)

// Provider is one Mistral plan account of one run.
type Provider struct {
	account string
	store   secrets.Store
	client  *http.Client
	// baseURL overrides api.mistral.ai/v1 (tests).
	baseURL string
}

// New creates a provider that keeps keys in store.
func New(store secrets.Store) *Provider {
	return &Provider{store: store, client: &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// ID is the stable provider identifier.
func (*Provider) ID() string { return "mistral" }

// DisplayName is the terminal display name.
func (*Provider) DisplayName() string { return "Mistral" }

// AcceptsSecret is false for usage: the key comes from the keyring, not stdin.
func (*Provider) AcceptsSecret() bool { return false }

// BindFlags adds the account parameters (never the key).
func (p *Provider) BindFlags(fs *flag.FlagSet) {
	fs.StringVar(&p.account, "account", "", "Account id: names the key in the OS keyring (required)")
}

// Validate checks the flags before any keyring or network access.
func (p *Provider) Validate() error {
	if !secrets.ValidAccount(p.account) {
		return errors.New("--account is required: letters, digits, '.', '_' or '-', at most 128")
	}
	return nil
}

func (p *Provider) token(ctx context.Context) (string, error) {
	token, err := secrets.Get(ctx, p.store, secrets.MistralKey(p.account))
	if errors.Is(err, secrets.ErrNotFound) {
		return "", &usage.Error{Code: usage.CodeSignedOut, Reason: ReasonNotConnected, Message: "Mistral: account not connected — connect it from Settings"}
	}
	if err != nil {
		return "", keyringError(err)
	}
	return token, nil
}

func keyringError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return &usage.Error{Code: usage.CodeUnavailable, Reason: ReasonKeyringUnavailable, Message: "Mistral: the OS keyring is not available: " + err.Error()}
}

// Fetch reads both billing documents and maps the plan's usage.
func (p *Provider) Fetch(ctx context.Context, _ string) (usage.Usage, error) {
	token, err := p.token(ctx)
	if err != nil {
		return usage.Usage{}, err
	}
	subscription, budget, err := p.read(ctx, token)
	if err != nil {
		return usage.Usage{}, err
	}
	return mapResponse(subscription, budget)
}

// RawResponse returns both answers for the diagnostic report. Unlike Fetch it
// does not map them, so an unknown shape remains available for diagnosis.
func (p *Provider) RawResponse(ctx context.Context) (string, []byte, error) {
	token, err := p.token(ctx)
	if err != nil {
		return "", nil, err
	}
	subscription, budget, err := p.read(ctx, token)
	if err != nil {
		return "", nil, err
	}
	raw := make([]byte, 0, len(subscription)+len(budget)+32)
	raw = append(raw, `{"subscription":`...)
	raw = append(raw, subscription...)
	raw = append(raw, `,"budget":`...)
	raw = append(raw, budget...)
	raw = append(raw, '}')
	return EndpointLabel, raw, nil
}

// SetToken verifies the key with both billing reads and stores it only after a
// successful mapping. It returns the plan name where Copilot returns a login.
func (p *Provider) SetToken(ctx context.Context, token string, verify bool) (string, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", errors.New("empty token")
	}
	level := ""
	if verify {
		subscription, budget, err := p.read(ctx, token)
		if err != nil {
			return "", err
		}
		mapped, err := mapResponse(subscription, budget)
		if err != nil {
			return "", err
		}
		if mapped.PlanTier != nil {
			level = *mapped.PlanTier
		}
	}
	if err := secrets.Set(ctx, p.store, secrets.MistralKey(p.account), token); err != nil {
		return "", keyringError(err)
	}
	return level, nil
}

// DeleteToken removes the account's key (disconnect, account removal).
func (p *Provider) DeleteToken(ctx context.Context) error {
	if err := secrets.Delete(ctx, p.store, secrets.MistralKey(p.account)); err != nil {
		return keyringError(err)
	}
	return nil
}

// read gets both documents under one deadline. A failure of either one fails
// the read explicitly; partial usage is never returned as if it were complete.
func (p *Provider) read(ctx context.Context, token string) ([]byte, []byte, error) {
	callCtx, cancel := context.WithTimeout(ctx, CallTimeout)
	defer cancel()
	subscription, status, err := p.get(callCtx, token, subscriptionPath)
	if err != nil {
		return nil, nil, classify(err, token)
	}
	if err := checkAnswer(subscription, status); err != nil {
		return nil, nil, err
	}
	budget, status, err := p.get(callCtx, token, budgetPath)
	if err != nil {
		return nil, nil, classify(err, token)
	}
	if err := checkAnswer(budget, status); err != nil {
		return nil, nil, err
	}
	return subscription, budget, nil
}

func (p *Provider) get(ctx context.Context, token, path string) ([]byte, int, error) {
	base := p.baseURL
	if base == "" {
		base = DefaultBaseURL
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("build Mistral billing request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", buildinfo.Name+"/"+buildinfo.Version)
	response, err := p.client.Do(request)
	if err != nil {
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			return nil, 0, fmt.Errorf("timeout calling Mistral: %w", context.DeadlineExceeded)
		}
		return nil, 0, fmt.Errorf("network error calling Mistral: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(response.Body, maxBody))
	if err != nil {
		return nil, 0, fmt.Errorf("read Mistral response: %w", err)
	}
	return redact(data, token), response.StatusCode, nil
}

// checkAnswer classifies the status before looking at a success document. Error
// bodies are never quoted: they can echo account data or the credential.
func checkAnswer(data []byte, status int) error {
	switch status {
	case http.StatusOK:
		if !json.Valid(data) {
			return &usage.Error{Code: usage.CodeUnavailable, Message: "Mistral: invalid JSON response"}
		}
		return nil
	case http.StatusUnauthorized:
		return &usage.Error{Code: usage.CodeSignedOut, Reason: ReasonTokenRejected, Message: "Mistral: the API key was rejected, reconnect the account"}
	case http.StatusForbidden:
		return &usage.Error{Code: usage.CodeUnavailable, Reason: ReasonPermissionDenied, Message: "Mistral: the account cannot read its billing usage"}
	case http.StatusNotFound:
		return &usage.Error{Code: usage.CodeUnavailable, Reason: ReasonEndpointUnavailable, Message: "Mistral: the billing endpoint is not available for this account"}
	default:
		return &usage.Error{Code: usage.CodeUnavailable, Message: "Mistral: billing answered HTTP " + strconv.Itoa(status)}
	}
}

func classify(err error, token string) error {
	var known *usage.Error
	if errors.As(err, &known) {
		return known
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return &usage.Error{Code: usage.CodeUnavailable, Message: redactText(err.Error(), token)}
}

// redact removes both the literal key and its JSON-escaped form. A key with
// JSON syntax characters is replaced only in escaped form, so the document
// stays valid JSON.
func redact(data []byte, token string) []byte {
	if token == "" {
		return data
	}
	encoded, _ := json.Marshal(token)
	escaped := encoded[1 : len(encoded)-1]
	data = bytes.ReplaceAll(data, escaped, []byte("[redacted]"))
	if string(escaped) == token || strings.ContainsAny(token, "\"\\") || strings.ContainsFunc(token, func(r rune) bool { return r < 0x20 }) {
		return data
	}
	return bytes.ReplaceAll(data, []byte(token), []byte("[redacted]"))
}

func redactText(text, token string) string {
	return string(redact([]byte(text), token))
}
