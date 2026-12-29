package mistral_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/mistral"
	"github.com/suppressio/aipermiler/gocore/internal/secrets"
	"github.com/suppressio/aipermiler/gocore/internal/usage"
)

const token = "synthetic-api-key-value"

var errNoKeyring = errors.New("no secret service")

type request struct {
	method, path, authorization string
}

type fakeMistral struct {
	*httptest.Server
	mu                 sync.Mutex
	subscriptionStatus int
	subscriptionBody   string
	budgetStatus       int
	budgetBody         string
	requests           []request
}

func newFakeMistral(t *testing.T) *fakeMistral {
	t.Helper()
	f := &fakeMistral{subscriptionBody: string(fixture(t, "subscription")), budgetBody: string(fixture(t, "budget-separate"))}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.requests = append(f.requests, request{r.Method, r.URL.Path, r.Header.Get("Authorization")})
		status, body := f.budgetStatus, f.budgetBody
		switch r.URL.Path {
		case "/v1/billing/subscription":
			status, body = f.subscriptionStatus, f.subscriptionBody
		case "/v1/billing/budget":
		default:
			status, body = http.StatusNotFound, `{"message":"synthetic not found"}`
		}
		f.mu.Unlock()
		if status != 0 {
			w.WriteHeader(status)
		}
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeMistral) seen() []request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]request(nil), f.requests...)
}

func (f *fakeMistral) answer(subscriptionStatus, subscriptionBody, budgetStatus, budgetBody string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.subscriptionStatus, f.subscriptionBody = statusCode(subscriptionStatus), subscriptionBody
	f.budgetStatus, f.budgetBody = statusCode(budgetStatus), budgetBody
}

func statusCode(value string) int {
	switch value {
	case "401":
		return http.StatusUnauthorized
	case "403":
		return http.StatusForbidden
	case "404":
		return http.StatusNotFound
	case "500":
		return http.StatusInternalServerError
	default:
		return 0
	}
}

func provider(t *testing.T, base string, store secrets.Store) *mistral.Provider {
	t.Helper()
	p := mistral.NewForTest(store, base+"/v1")
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	p.BindFlags(fs)
	if err := fs.Parse([]string{"--account", "mistral-1"}); err != nil {
		t.Fatal(err)
	}
	if err := p.Validate(); err != nil {
		t.Fatal(err)
	}
	return p
}

func connectedStore(t *testing.T) *secrets.Memory {
	t.Helper()
	store := &secrets.Memory{}
	if err := store.Set(secrets.MistralKey("mistral-1"), token); err != nil {
		t.Fatal(err)
	}
	return store
}

func TestValidate(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{}, {"--account", "a/b"}, {"--account", ""}} {
		p := mistral.New(&secrets.Memory{})
		fs := flag.NewFlagSet("t", flag.ContinueOnError)
		p.BindFlags(fs)
		if err := fs.Parse(args); err != nil {
			t.Fatal(err)
		}
		if p.Validate() == nil {
			t.Errorf("%v: Validate() accepted invalid flags", args)
		}
	}
}

func TestFetch(t *testing.T) {
	t.Parallel()
	api := newFakeMistral(t)
	got, err := provider(t, api.URL, connectedStore(t)).Fetch(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.QuotaWindows) != 4 || got.PlanTier == nil || *got.PlanTier != "INDIVIDUAL" || got.SubscriptionRenewsAt != nil {
		t.Fatalf("usage = %+v", got)
	}
	seen := api.seen()
	if len(seen) != 2 || seen[0].method != http.MethodGet || seen[0].path != "/v1/billing/subscription" ||
		seen[1].path != "/v1/billing/budget" || seen[0].authorization != "Bearer "+token || seen[1].authorization != "Bearer "+token {
		t.Errorf("requests = %+v", seen)
	}
}

func TestStates(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name                             string
		subscriptionStatus, budgetStatus string
		subscriptionBody, budgetBody     string
		code                             usage.Code
		reason, endpoint                 string
	}{
		{name: "subscription rejects key", subscriptionStatus: "401", subscriptionBody: `{"message":"synthetic"}`, code: usage.CodeSignedOut, reason: mistral.ReasonTokenRejected},
		{name: "budget rejects key", budgetStatus: "401", budgetBody: `{"message":"synthetic"}`, code: usage.CodeSignedOut, reason: mistral.ReasonTokenRejected},
		{name: "subscription permission", subscriptionStatus: "403", subscriptionBody: `{}`, code: usage.CodeUnavailable, reason: mistral.ReasonPermissionDenied},
		{name: "budget permission", budgetStatus: "403", budgetBody: `{}`, code: usage.CodeUnavailable, reason: mistral.ReasonPermissionDenied},
		{name: "budget route unavailable", budgetStatus: "404", budgetBody: `{}`, code: usage.CodeUnavailable, reason: mistral.ReasonEndpointUnavailable},
		{name: "server error", budgetStatus: "500", budgetBody: `synthetic-maintenance`, code: usage.CodeUnavailable},
		{name: "invalid subscription JSON", subscriptionBody: `synthetic-challenge`, code: usage.CodeUnavailable},
		{name: "invalid budget JSON", budgetBody: `synthetic-challenge`, code: usage.CodeUnavailable},
		{name: "unknown budget shape", budgetBody: `{"surprise":true}`, code: usage.CodeFormatDrift, endpoint: mistral.BudgetEndpoint},
		{name: "unknown subscription shape", subscriptionBody: `{"surprise":true}`, code: usage.CodeFormatDrift, endpoint: mistral.SubscriptionEndpoint},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			api := newFakeMistral(t)
			subscriptionBody, budgetBody := tt.subscriptionBody, tt.budgetBody
			if subscriptionBody == "" {
				subscriptionBody = string(fixture(t, "subscription"))
			}
			if budgetBody == "" {
				budgetBody = string(fixture(t, "budget-separate"))
			}
			api.answer(tt.subscriptionStatus, subscriptionBody, tt.budgetStatus, budgetBody)
			_, err := provider(t, api.URL, connectedStore(t)).Fetch(context.Background(), "")
			e := asUsageError(t, err)
			if e.Code != tt.code || e.Reason != tt.reason || e.Endpoint != tt.endpoint {
				t.Fatalf("%+v; want %s/%s/%s", e, tt.code, tt.reason, tt.endpoint)
			}
			for _, text := range []string{token, "synthetic-maintenance", "synthetic-challenge"} {
				if strings.Contains(e.Message, text) {
					t.Errorf("message quotes %q: %s", text, e.Message)
				}
			}
			if tt.code == usage.CodeFormatDrift && e.Shape == nil {
				t.Errorf("drift without shape: %+v", e)
			}
		})
	}
}

func TestRedirectIsNotFollowed(t *testing.T) {
	t.Parallel()
	var elsewhere []request
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		elsewhere = append(elsewhere, request{r.Method, r.URL.Path, r.Header.Get("Authorization")})
		_, _ = io.WriteString(w, `{}`)
	}))
	defer other.Close()
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusFound)
	}))
	defer api.Close()
	_, err := provider(t, api.URL, connectedStore(t)).Fetch(context.Background(), "")
	if e := asUsageError(t, err); e.Code != usage.CodeUnavailable || len(elsewhere) != 0 {
		t.Fatalf("%+v, requests elsewhere %d", e, len(elsewhere))
	}
}

func TestNotConnectedAndKeyringUnavailable(t *testing.T) {
	t.Parallel()
	api := newFakeMistral(t)
	_, err := provider(t, api.URL, &secrets.Memory{}).Fetch(context.Background(), "")
	if e := asUsageError(t, err); e.Code != usage.CodeSignedOut || e.Reason != mistral.ReasonNotConnected {
		t.Fatalf("%+v", e)
	}
	_, err = provider(t, api.URL, &secrets.Memory{Err: errNoKeyring}).Fetch(context.Background(), "")
	if e := asUsageError(t, err); e.Code != usage.CodeUnavailable || e.Reason != mistral.ReasonKeyringUnavailable || !strings.Contains(e.Message, "no secret service") {
		t.Fatalf("%+v", e)
	}
	if _, _, err := provider(t, api.URL, &secrets.Memory{}).RawResponse(context.Background()); asUsageError(t, err).Code != usage.CodeSignedOut {
		t.Fatalf("raw without a token: %v", err)
	}
	if len(api.seen()) != 0 {
		t.Errorf("network called without a token: %v", api.seen())
	}
}

func TestDeadlineCancelsTheRequest(t *testing.T) {
	t.Parallel()
	started := make(chan struct{})
	api := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		close(started)
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
			t.Error("the request was not cancelled at the deadline")
		}
	}))
	defer api.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_, err := provider(t, api.URL, connectedStore(t)).Fetch(ctx, "")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Fetch = %v; want a deadline", err)
	}
	<-started
}

func TestTokens(t *testing.T) {
	t.Parallel()
	api := newFakeMistral(t)
	store := &secrets.Memory{}
	p := provider(t, api.URL, store)
	if _, err := p.SetToken(context.Background(), "  ", true); err == nil || len(api.seen()) != 0 {
		t.Fatalf("an empty key was accepted (%v) or the network was called", err)
	}
	api.answer("401", `{"message":"synthetic"}`, "0", string(fixture(t, "budget-separate")))
	if _, err := p.SetToken(context.Background(), "wrong-key", true); asUsageError(t, err).Code != usage.CodeSignedOut {
		t.Fatalf("rejected key: %v", err)
	}
	if _, err := store.Get(secrets.MistralKey("mistral-1")); !errors.Is(err, secrets.ErrNotFound) {
		t.Fatal("a rejected key was stored")
	}
	api.answer("0", string(fixture(t, "subscription")), "0", string(fixture(t, "budget-separate")))
	level, err := p.SetToken(context.Background(), token+"\n", true)
	if err != nil || level != "INDIVIDUAL" {
		t.Fatalf("SetToken = %q, %v", level, err)
	}
	if v, _ := store.Get(secrets.MistralKey("mistral-1")); v != token {
		t.Fatalf("stored %q", v)
	}
	before := len(api.seen())
	if level, err := p.SetToken(context.Background(), "unchecked-key", false); err != nil || level != "" || len(api.seen()) != before {
		t.Fatalf("SetToken unverified = %q, %v, calls %d", level, err, len(api.seen()))
	}
	if err := p.DeleteToken(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(secrets.MistralKey("mistral-1")); !errors.Is(err, secrets.ErrNotFound) {
		t.Fatal("key still stored after delete")
	}
	if err := p.DeleteToken(context.Background()); err != nil {
		t.Fatalf("deleting a missing key: %v", err)
	}
}

func TestRawResponse(t *testing.T) {
	t.Parallel()
	api := newFakeMistral(t)
	endpoint, raw, err := provider(t, api.URL, connectedStore(t)).RawResponse(context.Background())
	if err != nil || endpoint != mistral.EndpointLabel || !json.Valid(raw) {
		t.Fatalf("RawResponse = %q, %s, %v", endpoint, raw, err)
	}
	var document map[string]json.RawMessage
	if err := json.Unmarshal(raw, &document); err != nil || document["subscription"] == nil || document["budget"] == nil {
		t.Fatalf("raw document = %s, %v", raw, err)
	}
	api.answer("0", string(fixture(t, "subscription")), "0", `{"surprise":true}`)
	if _, _, err := provider(t, api.URL, connectedStore(t)).RawResponse(context.Background()); err != nil {
		t.Fatalf("raw of an unknown shape must remain available for diagnostics: %v", err)
	}
}

func TestTheKeyNeverComesBack(t *testing.T) {
	t.Parallel()
	special := "synthetic-\"-\\-<-key"
	store := &secrets.Memory{}
	if err := store.Set(secrets.MistralKey("mistral-1"), special); err != nil {
		t.Fatal(err)
	}
	subscription, _ := json.Marshal(map[string]any{"enterprise": false, "payg_enabled": false, "plan_name": special, "vibe_payg_enabled": false})
	api := newFakeMistral(t)
	api.answer("0", string(subscription), "0", string(fixture(t, "budget-separate")))
	p := provider(t, api.URL, store)
	_, raw, err := p.RawResponse(context.Background())
	if err != nil || !json.Valid(raw) || bytes.Contains(raw, []byte(special)) {
		t.Errorf("raw carries the key or is invalid: %s, %v", raw, err)
	}
	got, err := p.Fetch(context.Background(), "")
	if err != nil || got.PlanTier == nil || *got.PlanTier != "[redacted]" {
		t.Errorf("Fetch = %+v, %v", got, err)
	}
	api.answer("500", `{"message":`+strconvQuote(special)+`}`, "0", string(fixture(t, "budget-separate")))
	_, err = p.Fetch(context.Background(), "")
	if e := asUsageError(t, err); strings.Contains(e.Message, special) {
		t.Errorf("error carries the key: %s", e.Message)
	}
}

func strconvQuote(value string) string {
	encoded, _ := json.Marshal(value)
	return string(encoded)
}

func TestConstants(t *testing.T) {
	t.Parallel()
	if mistral.DefaultBaseURL != "https://api.mistral.ai/v1" || mistral.CallTimeout != 10*time.Second ||
		mistral.SubscriptionEndpoint != "GET api.mistral.ai/v1/billing/subscription" ||
		mistral.BudgetEndpoint != "GET api.mistral.ai/v1/billing/budget" ||
		secrets.MistralKey("mistral-1") != "mistral/mistral-1" {
		t.Errorf("unexpected Mistral constants")
	}
}
