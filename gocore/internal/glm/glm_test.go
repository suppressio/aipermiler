package glm_test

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

	"github.com/suppressio/aipermiler/gocore/internal/glm"
	"github.com/suppressio/aipermiler/gocore/internal/secrets"
	"github.com/suppressio/aipermiler/gocore/internal/usage"
)

const token = "synthetic-api-key-value"

var errNoKeyring = errors.New("no secret service")

// request is what the fake z.ai saw.
type request struct {
	method, path, authorization, language string
}

// fakeZAI answers every request alike and records what it was asked.
type fakeZAI struct {
	*httptest.Server
	mu       sync.Mutex
	status   int
	body     string
	requests []request
}

func newFakeZAI(t *testing.T, status int, body string) *fakeZAI {
	t.Helper()
	f := &fakeZAI{status: status, body: body}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.requests = append(f.requests, request{r.Method, r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("Accept-Language")})
		status, body := f.status, f.body
		f.mu.Unlock()
		if status != 0 {
			w.WriteHeader(status)
		}
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(f.Close)
	return f
}

func (f *fakeZAI) seen() []request {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]request(nil), f.requests...)
}

// answer changes the body of the next answers (the status stays).
func (f *fakeZAI) answer(body string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.body = body
}

func provider(t *testing.T, base string, store secrets.Store) *glm.Provider {
	t.Helper()
	p := glm.NewForTest(store, base)
	fs := flag.NewFlagSet("t", flag.ContinueOnError)
	p.BindFlags(fs)
	if err := fs.Parse([]string{"--account", "glm-1"}); err != nil {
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
	if err := store.Set(secrets.GLMKey("glm-1"), token); err != nil {
		t.Fatal(err)
	}
	return store
}

func liteBody(t *testing.T) string {
	t.Helper()
	return string(fixture(t, "lite"))
}

func TestValidate(t *testing.T) {
	t.Parallel()
	for _, args := range [][]string{{}, {"--account", "a/b"}, {"--account", ""}} {
		p := glm.New(&secrets.Memory{})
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

// One GET with the key as a Bearer, the two windows of the plan and its tier.
func TestFetch(t *testing.T) {
	t.Parallel()
	zai := newFakeZAI(t, 0, liteBody(t))
	got, err := provider(t, zai.URL, connectedStore(t)).Fetch(context.Background(), "")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.QuotaWindows) != 2 || got.PlanTier == nil || *got.PlanTier != "lite" || got.SubscriptionRenewsAt != nil {
		t.Fatalf("usage = %+v", got)
	}
	five, week := got.QuotaWindows[0], got.QuotaWindows[1]
	if five.ID != "glm-5h" || five.Label != "5-hour credits" || five.PeriodType != usage.PeriodRollingHours || *five.PeriodLength != 5 ||
		five.Unit != usage.UnitCount || five.Used != 500 || *five.Total != 2000 || five.ResetsAt == nil || !five.ResetsAt.Equal(time.UnixMilli(1795989661525).UTC()) {
		t.Errorf("5-hour window = %+v", five)
	}
	if week.ID != "glm-7d" || week.Label != "Weekly credits" || week.PeriodType != usage.PeriodRollingDays || *week.PeriodLength != 7 ||
		week.Unit != usage.UnitCount || week.Used != 2500 || *week.Total != 10000 || week.ResetsAt == nil || !week.ResetsAt.Equal(time.UnixMilli(1796519274984).UTC()) {
		t.Errorf("weekly window = %+v", week)
	}
	seen := zai.seen()
	if len(seen) != 1 || seen[0].method != http.MethodGet || seen[0].path != "/api/monitor/usage/quota/limit" ||
		seen[0].authorization != "Bearer "+token || !strings.HasPrefix(seen[0].language, "en") {
		t.Errorf("requests = %+v", seen)
	}
}

// The contract's states, from the answer z.ai gives: errors come as HTTP 200
// with a body, so the envelope is read first and the status line only when it
// says nothing (#389).
func TestStates(t *testing.T) {
	t.Parallel()
	keyRejected, noKey, unknown := string(fixture(t, "error-401")), string(fixture(t, "error-1001")), string(fixture(t, "unknown-shape"))
	tests := []struct {
		name   string
		status int
		body   string
		code   usage.Code
		reason string
	}{
		{"wrong key: 401 envelope", 0, keyRejected, usage.CodeSignedOut, glm.ReasonTokenRejected},
		{"no key: 1001 envelope", 0, noKey, usage.CodeSignedOut, glm.ReasonNotConnected},
		{"another failed code", 0, `{"code":500,"msg":"synthetic failure","success":false}`, usage.CodeUnavailable, ""},
		{"HTTP 500 without an envelope", 500, "<html>synthetic-maintenance</html>", usage.CodeUnavailable, ""},
		{"HTTP 401 without an envelope", 401, `{"message":"synthetic"}`, usage.CodeUnavailable, ""},
		{"HTTP 503 with a 401 envelope: the envelope wins", 503, keyRejected, usage.CodeSignedOut, glm.ReasonTokenRejected},
		{"HTTP 200 with an unknown shape", 0, unknown, usage.CodeFormatDrift, ""},
		{"HTTP 200, not JSON", 0, "<html>synthetic-challenge</html>", usage.CodeUnavailable, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			zai := newFakeZAI(t, tt.status, tt.body)
			_, err := provider(t, zai.URL, connectedStore(t)).Fetch(context.Background(), "")
			e := asUsageError(t, err)
			if e.Code != tt.code || e.Reason != tt.reason {
				t.Fatalf("%+v; want %s/%s", e, tt.code, tt.reason)
			}
			for _, text := range []string{token, "synthetic-maintenance", "synthetic-challenge"} {
				if strings.Contains(e.Message, text) {
					t.Errorf("message quotes %q: %s", text, e.Message)
				}
			}
			if tt.code == usage.CodeFormatDrift && (e.Endpoint != glm.EndpointLabel || e.Shape == nil) {
				t.Errorf("drift without endpoint or shape: %+v", e)
			}
			if tt.code != usage.CodeFormatDrift && (e.Endpoint != "" || e.Shape != nil) {
				t.Errorf("endpoint or shape outside a drift: %+v", e)
			}
		})
	}
}

// The key goes to api.z.ai only: a redirect is not followed.
func TestRedirectIsNotFollowed(t *testing.T) {
	t.Parallel()
	var elsewhere []request
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		elsewhere = append(elsewhere, request{r.Method, r.URL.Path, r.Header.Get("Authorization"), ""})
		_, _ = io.WriteString(w, liteBody(t))
	}))
	defer other.Close()
	zai := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, other.URL+r.URL.Path, http.StatusFound)
	}))
	defer zai.Close()
	_, err := provider(t, zai.URL, connectedStore(t)).Fetch(context.Background(), "")
	if e := asUsageError(t, err); e.Code != usage.CodeUnavailable || len(elsewhere) != 0 {
		t.Fatalf("%+v, requests elsewhere %d", e, len(elsewhere))
	}
}

func TestNotConnectedAndKeyringUnavailable(t *testing.T) {
	t.Parallel()
	zai := newFakeZAI(t, 0, liteBody(t))
	_, err := provider(t, zai.URL, &secrets.Memory{}).Fetch(context.Background(), "")
	if e := asUsageError(t, err); e.Code != usage.CodeSignedOut || e.Reason != glm.ReasonNotConnected {
		t.Fatalf("%+v", e)
	}
	_, err = provider(t, zai.URL, &secrets.Memory{Err: errNoKeyring}).Fetch(context.Background(), "")
	if e := asUsageError(t, err); e.Code != usage.CodeUnavailable || e.Reason != glm.ReasonKeyringUnavailable || !strings.Contains(e.Message, "no secret service") {
		t.Fatalf("%+v", e)
	}
	if _, _, err := provider(t, zai.URL, &secrets.Memory{}).RawResponse(context.Background()); asUsageError(t, err).Code != usage.CodeSignedOut {
		t.Fatalf("raw without a token: %v", err)
	}
	if len(zai.seen()) != 0 {
		t.Errorf("network called without a token: %v", zai.seen())
	}
}

// A z.ai that never answers: the request is cancelled at the deadline.
func TestDeadlineCancelsTheRequest(t *testing.T) {
	t.Parallel()
	started := make(chan struct{})
	zai := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		close(started)
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
			t.Error("the request was not cancelled at the deadline")
		}
	}))
	defer zai.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()
	_, err := provider(t, zai.URL, connectedStore(t)).Fetch(ctx, "")
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Fetch = %v; want a deadline", err)
	}
	<-started
}

// blockingStore never answers until released: a keyring waiting on an unlock prompt.
type blockingStore struct{ release chan struct{} }

func (b blockingStore) Get(string) (string, error) { <-b.release; return token, nil }
func (b blockingStore) Set(string, string) error   { <-b.release; return nil }
func (b blockingStore) Delete(string) error        { <-b.release; return nil }

func TestKeyringBoundedByTheDeadline(t *testing.T) {
	t.Parallel()
	store := blockingStore{release: make(chan struct{})}
	defer close(store.release)
	zai := newFakeZAI(t, 0, liteBody(t))
	p := provider(t, zai.URL, store)
	short := func() (context.Context, context.CancelFunc) {
		return context.WithTimeout(context.Background(), 50*time.Millisecond)
	}
	ctx, cancel := short()
	defer cancel()
	if _, err := p.Fetch(ctx, ""); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Fetch = %v; want a deadline", err)
	}
	ctx2, cancel2 := short()
	defer cancel2()
	if _, err := p.SetToken(ctx2, token, true); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("SetToken = %v; want a deadline", err)
	}
	ctx3, cancel3 := short()
	defer cancel3()
	if err := p.DeleteToken(ctx3); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("DeleteToken = %v; want a deadline", err)
	}
	// Only the verification read of SetToken reached the network: it comes before
	// the keyring. Fetch and RawResponse read the key first.
	if len(zai.seen()) != 1 {
		t.Errorf("network called beyond the verification read: %v", zai.seen())
	}
}

// `token set` checks the key with one quota read and answers the plan's level
// in place of a user name; a key z.ai rejects is never stored.
func TestTokens(t *testing.T) {
	t.Parallel()
	zai := newFakeZAI(t, 0, liteBody(t))
	store := &secrets.Memory{}
	p := provider(t, zai.URL, store)
	if _, err := p.SetToken(context.Background(), "  ", true); err == nil || len(zai.seen()) != 0 {
		t.Fatalf("an empty key was accepted (%v) or the network was called", err)
	}
	zai.answer(string(fixture(t, "error-401")))
	if _, err := p.SetToken(context.Background(), "wrong-key", true); asUsageError(t, err).Code != usage.CodeSignedOut {
		t.Fatalf("rejected key: %v", err)
	}
	if _, err := store.Get(secrets.GLMKey("glm-1")); !errors.Is(err, secrets.ErrNotFound) {
		t.Fatal("a rejected key was stored")
	}
	zai.answer(liteBody(t))
	level, err := p.SetToken(context.Background(), token+"\n", true)
	if err != nil || level != "lite" {
		t.Fatalf("SetToken = %q, %v", level, err)
	}
	if v, _ := store.Get(secrets.GLMKey("glm-1")); v != token {
		t.Fatalf("stored %q", v)
	}
	if seen := zai.seen(); len(seen) != 2 || seen[1].authorization != "Bearer "+token {
		t.Errorf("requests = %+v", seen)
	}
	if level, err := p.SetToken(context.Background(), "unchecked-key", false); err != nil || level != "" || len(zai.seen()) != 2 {
		t.Fatalf("SetToken unverified = %q, %v, calls %d", level, err, len(zai.seen()))
	}
	if v, _ := store.Get(secrets.GLMKey("glm-1")); v != "unchecked-key" {
		t.Fatalf("stored %q", v)
	}
	if err := p.DeleteToken(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Get(secrets.GLMKey("glm-1")); !errors.Is(err, secrets.ErrNotFound) {
		t.Fatal("key still stored after delete")
	}
	if err := p.DeleteToken(context.Background()); err != nil {
		t.Fatalf("deleting a missing key: %v", err)
	}
	if err := store.Set(secrets.GLMKey("glm-1"), token); err != nil {
		t.Fatal(err)
	}
	store.Err = errNoKeyring
	if err := p.DeleteToken(context.Background()); asUsageError(t, err).Code != usage.CodeUnavailable {
		t.Fatalf("delete with an unavailable keyring: %v", err)
	}
}

func TestRawResponse(t *testing.T) {
	t.Parallel()
	zai := newFakeZAI(t, 0, liteBody(t))
	endpoint, raw, err := provider(t, zai.URL, connectedStore(t)).RawResponse(context.Background())
	if err != nil || endpoint != glm.EndpointLabel || string(raw) != liteBody(t) {
		t.Fatalf("RawResponse = %q, %s, %v", endpoint, raw, err)
	}
	zai.answer(string(fixture(t, "error-401")))
	if _, _, err := provider(t, zai.URL, connectedStore(t)).RawResponse(context.Background()); asUsageError(t, err).Code != usage.CodeSignedOut {
		t.Fatalf("raw of a rejected key: %v", err)
	}
}

// Whatever z.ai answers, the key never comes back: not in the raw document,
// not in a message, not in a drift shape (review of #390).
func TestTheKeyNeverComesBack(t *testing.T) {
	t.Parallel()
	marshaled, _ := json.Marshal(token)
	escaped := string(marshaled)
	echoing := `{"code":200,"msg":"` + token + `","success":true,"data":{"level":"` + token + `","limits":[{"type":"CREDIT_LIMIT","unit":3,"number":5,"usage":2000,"currentValue":1,"nextResetTime":1795989661525}],"synthetic\u003ckey\u003e":` + escaped + `}}`
	zai := newFakeZAI(t, 0, echoing)
	p := provider(t, zai.URL, connectedStore(t))
	_, raw, err := p.RawResponse(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(raw, []byte(token)) || !json.Valid(raw) {
		t.Errorf("the raw document carries the key or is no longer JSON: %s", raw)
	}
	got, err := p.Fetch(context.Background(), "")
	if err != nil || got.PlanTier == nil || *got.PlanTier == token {
		t.Errorf("Fetch = %+v, %v", got, err)
	}
	zai.answer(`{"code":200,"msg":"` + token + `","success":false}`)
	_, err = p.Fetch(context.Background(), "")
	if e := asUsageError(t, err); strings.Contains(e.Message, token) {
		t.Errorf("a failure message carries the key: %s", e.Message)
	}
	// An answer that echoes the key and has no window is a drift whose shape
	// holds types only.
	zai.answer(`{"code":200,"msg":"` + token + `","success":true,"data":{"level":"` + token + `","limits":[],"synthetic\u003ckey\u003e":` + escaped + `}}`)
	_, err = p.Fetch(context.Background(), "")
	e := asUsageError(t, err)
	shape, _ := json.Marshal(e.Shape)
	if e.Code != usage.CodeFormatDrift || bytes.Contains(shape, []byte(token)) || strings.Contains(e.Message, token) || strings.Contains(e.Endpoint, token) {
		t.Errorf("the drift carries the key: %s %s %s %s", e.Code, e.Endpoint, e.Message, shape)
	}
}

// The real endpoint and the keyring entry are the documented ones.
func TestConstants(t *testing.T) {
	t.Parallel()
	if glm.EndpointLabel != "GET api.z.ai/api/monitor/usage/quota/limit" || secrets.GLMKey("glm-1") != "glm/glm-1" {
		t.Errorf("endpoint %q, key %q", glm.EndpointLabel, secrets.GLMKey("glm-1"))
	}
}
