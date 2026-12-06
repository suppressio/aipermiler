// Package glm reads the usage of a z.ai GLM Coding Plan (approach confirmed on
// #389) and owns the plan's API key: it lives in the OS keyring under the
// account id (the Copilot model, #179), written by `token set` (the key on
// stdin) and read by `usage`. The key never crosses argv or the JSON documents.
package glm

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/buildinfo"
	"github.com/suppressio/aipermiler/gocore/internal/secrets"
	"github.com/suppressio/aipermiler/gocore/internal/usage"
)

// DefaultBaseURL is z.ai's API: the key goes nowhere else (redirects are not followed).
const DefaultBaseURL = "https://api.z.ai"

// quotaPath is the usage endpoint, verified by a real run (#389).
const quotaPath = "/api/monitor/usage/quota/limit"

// CallTimeout bounds the request (AGENTS.md: at most 10 seconds).
const CallTimeout = 10 * time.Second

// maxBody bounds the answer: a usage document is a few KB.
const maxBody = 4 << 20

// Provider is one GLM plan account of one run.
type Provider struct {
	account string
	store   secrets.Store
	client  *http.Client
	// baseURL overrides api.z.ai (tests).
	baseURL string
}

// New creates a provider that keeps keys in store.
func New(store secrets.Store) *Provider {
	return &Provider{store: store, client: &http.Client{
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// ID is the stable provider identifier.
func (*Provider) ID() string { return "glm" }

// DisplayName is the terminal display name.
func (*Provider) DisplayName() string { return "GLM" }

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
	token, err := secrets.Get(ctx, p.store, secrets.GLMKey(p.account))
	if errors.Is(err, secrets.ErrNotFound) {
		return "", &usage.Error{Code: usage.CodeSignedOut, Reason: ReasonNotConnected, Message: "GLM: account not connected — connect it from Settings"}
	}
	if err != nil {
		return "", keyringError(err)
	}
	return token, nil
}

// keyringError: an unreachable keyring, or one that did not answer in time (a pending
// unlock prompt) — then the deadline wins and the error is a timeout.
func keyringError(err error) error {
	if errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return &usage.Error{Code: usage.CodeUnavailable, Reason: ReasonKeyringUnavailable, Message: "GLM: the OS keyring is not available: " + err.Error()}
}

// Fetch reads the usage with the stored key.
func (p *Provider) Fetch(ctx context.Context, _ string) (usage.Usage, error) {
	token, err := p.token(ctx)
	if err != nil {
		return usage.Usage{}, err
	}
	data, status, err := p.get(ctx, token)
	if err != nil {
		return usage.Usage{}, classify(err, token)
	}
	if err := checkAnswer(data, status); err != nil {
		return usage.Usage{}, err
	}
	return mapResponse(data)
}

// RawResponse is z.ai's answer, for the diagnostic report (the client redacts it).
func (p *Provider) RawResponse(ctx context.Context) (string, []byte, error) {
	token, err := p.token(ctx)
	if err != nil {
		return "", nil, err
	}
	data, status, err := p.get(ctx, token)
	if err != nil {
		return "", nil, classify(err, token)
	}
	if err := checkAnswer(data, status); err != nil {
		return "", nil, err
	}
	return EndpointLabel, data, nil
}

// SetToken checks a key with one quota read and stores it: the Personal Coding
// Plan key pasted in Settings. It returns the plan's level where Copilot returns
// the user name. verify false stores it unchecked (""), without a network call.
func (p *Provider) SetToken(ctx context.Context, token string, verify bool) (string, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return "", errors.New("empty token")
	}
	level := ""
	if verify {
		var err error
		if level, err = p.planLevel(ctx, token); err != nil {
			return "", classify(err, token)
		}
	}
	if err := secrets.Set(ctx, p.store, secrets.GLMKey(p.account), token); err != nil {
		return "", keyringError(err)
	}
	return level, nil
}

// DeleteToken removes the account's key (disconnect, account removal).
func (p *Provider) DeleteToken(ctx context.Context) error {
	if err := secrets.Delete(ctx, p.store, secrets.GLMKey(p.account)); err != nil {
		return keyringError(err)
	}
	return nil
}

// planLevel is the verification of a key: one read, and the level of the plan.
func (p *Provider) planLevel(ctx context.Context, token string) (string, error) {
	data, status, err := p.get(ctx, token)
	if err != nil {
		return "", err
	}
	if err := checkAnswer(data, status); err != nil {
		return "", err
	}
	u, err := mapResponse(data)
	if err != nil {
		return "", err
	}
	if u.PlanTier == nil {
		return "", nil
	}
	return *u.PlanTier, nil
}

// get runs the one request and returns the body with its status: a failure
// envelope comes as HTTP 200, and a status that is not 200 may still carry
// one, so both go to checkAnswer. The error is the deadline or a transport
// failure.
func (p *Provider) get(ctx context.Context, token string) ([]byte, int, error) {
	base := p.baseURL
	if base == "" {
		base = DefaultBaseURL
	}
	callCtx, cancel := context.WithTimeout(ctx, CallTimeout)
	defer cancel()
	request, err := http.NewRequestWithContext(callCtx, http.MethodGet, base+quotaPath, nil)
	if err != nil {
		return nil, 0, fmt.Errorf("build quota request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("Accept", "application/json")
	// The headers of the call verified on #389; English keeps z.ai's texts the
	// same in every raw diagnostic document.
	request.Header.Set("Accept-Language", "en-US,en")
	request.Header.Set("User-Agent", buildinfo.Name+"/"+buildinfo.Version)
	response, err := p.client.Do(request)
	if err != nil {
		if errors.Is(callCtx.Err(), context.DeadlineExceeded) {
			return nil, 0, fmt.Errorf("timeout calling z.ai: %w", context.DeadlineExceeded)
		}
		// The transport error can quote the URL, never the key (it is a header).
		return nil, 0, fmt.Errorf("network error calling z.ai: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(response.Body, maxBody))
	if err != nil {
		return nil, 0, fmt.Errorf("read z.ai response: %w", err)
	}
	// z.ai has no reason to echo the key; should it ever, the raw document of
	// the diagnostic report must not carry it. A key has no JSON escapes, so
	// the document stays valid.
	return bytes.ReplaceAll(data, []byte(token), []byte("[redacted]")), response.StatusCode, nil
}

// classify maps a transport failure to the contract; a key that a message
// could quote is redacted. Provider errors keep their code.
func classify(err error, token string) error {
	var known *usage.Error
	if errors.As(err, &known) {
		return known
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return &usage.Error{Code: usage.CodeUnavailable, Message: strings.ReplaceAll(err.Error(), token, "[redacted]")}
}
