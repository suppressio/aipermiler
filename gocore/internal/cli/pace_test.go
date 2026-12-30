package cli_test

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/suppressio/aipermiler/gocore/internal/provider"
)

// keyedFake needs --account for a live read, as GLM, Mistral and Copilot do.
type keyedFake struct{ fakeProvider }

func (p *keyedFake) BindFlags(fs *flag.FlagSet) { p.fakeProvider.BindFlags(fs) }
func (p *keyedFake) Validate() error {
	if p.account == "" {
		return errors.New("--account is required")
	}
	return nil
}

const paceToken = "synthetic-token"

const paceSettings = `{"schemaVersion":1,"accounts":[
	{"id":"other-1","provider":"other","label":"Other","enabled":true},
	{"id":"fake-off","provider":"fake","label":"Off","enabled":false},
	{"id":"fake-1","provider":"fake","label":"Work","enabled":true},
	{"id":"fake-2","provider":"fake","label":"","enabled":true}]}`

const paceSnapshot = `{"schemaVersion":1, "provider":"fake","stale":%v,"pacing":{"windows":[
	{"id":"5h","used":3,"target":20,"ceiling":22.44,"trend":"steady","instantPace":2.91,"pacePercent":null,"judgement":{"verdict":"on-track"}},
	{"id":"7d","used":27,"target":1.8,"ceiling":2.9,"trend":null,"instantPace":0,"pacePercent":235.4,"judgement":{"verdict":"behind"}},
	{"id":"none","used":null,"target":null,"ceiling":null,"trend":null,"instantPace":null,"pacePercent":null,"judgement":{"verdict":"no-pacing"}}]}}
`

// serveFakeService answers like the core's service and names itself in api.json.
func serveFakeService(t *testing.T, answers map[string]string) {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+paceToken {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		body, ok := answers[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"schemaVersion":1,"provider":"fake","error":{"code":"signed_out","reason":"not_connected","message":"Sign in first"}}`))
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(server.Close)
	address, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	writeAPIFile(t, address.Port())
}

func writeAPIFile(t *testing.T, port string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("AIPERMILER_CONFIG_DIR", dir)
	info := fmt.Sprintf(`{"schemaVersion":1,"port":%s,"token":%q}`, port, paceToken)
	if err := os.WriteFile(filepath.Join(dir, "api.json"), []byte(info), 0o600); err != nil {
		t.Fatal(err)
	}
}

func keyed() provider.Provider { return &keyedFake{} }

func TestUsagePace(t *testing.T) { //nolint:paralleltest // t.Setenv
	fresh, stale := fmt.Sprintf(paceSnapshot, false), fmt.Sprintf(paceSnapshot, true)
	serveFakeService(t, map[string]string{
		"/api/v1/settings":                 paceSettings,
		"/api/v1/accounts/fake-1/snapshot": fresh,
		"/api/v1/accounts/fake-2/snapshot": stale,
	})

	// Without --account the first enabled account of the provider.
	code, stdout, stderr := run(t, []string{"usage", "fake", "--pace"}, strings.NewReader(""), keyed)
	want := `Fake (Work)
  5h: used 3%  target 20.0/h  ceiling 22.4/h  now 2.9/h  trend steady  on-track
  7d: used 27%  target 1.8/h  ceiling 2.9/h  now 0.0/h  pace 235%  behind
  none: no-pacing
`
	if code != 0 || stdout != want {
		t.Errorf("exit %d, stderr %q, stdout:\n%s\nwant:\n%s", code, stderr, stdout, want)
	}

	// --account names the one to show; an account without a label shows its id.
	code, stdout, _ = run(t, []string{"usage", "fake", "--pace", "--account", "fake-2"}, strings.NewReader(""), keyed)
	if code != 0 || !strings.HasPrefix(stdout, "Fake (fake-2) · stale\n") {
		t.Errorf("--account: exit %d, stdout %q", code, stdout)
	}

	// --json is the service's document, byte for byte.
	code, stdout, _ = run(t, []string{"usage", "fake", "--pace", "--json"}, strings.NewReader(""), keyed)
	if code != 0 || stdout != fresh {
		t.Errorf("--json: exit %d, stdout %q", code, stdout)
	}

	// A live read still needs the account.
	if code, _, _ := run(t, []string{"usage", "fake"}, strings.NewReader(""), keyed); code != 2 {
		t.Errorf("a live read without --account: exit %d; want 2", code)
	}
}

func TestUsagePaceErrors(t *testing.T) { //nolint:paralleltest // t.Setenv
	cases := []struct {
		name                  string
		args                  []string
		setup                 func(*testing.T)
		code, reason, message string
	}{
		{"no service", nil, func(t *testing.T) { t.Helper(); t.Setenv("AIPERMILER_CONFIG_DIR", t.TempDir()) },
			"unavailable", "service_not_running", "service not running"},
		{"dead port of a crashed service", nil, func(t *testing.T) {
			t.Helper()
			closed := httptest.NewServer(http.NotFoundHandler())
			address, _ := url.Parse(closed.URL)
			closed.Close()
			writeAPIFile(t, address.Port())
		}, "unavailable", "service_not_running", "service not running"},
		{"unknown account", []string{"--account", "nope"}, func(t *testing.T) {
			t.Helper()
			serveFakeService(t, map[string]string{"/api/v1/settings": paceSettings})
		}, "unavailable", "unknown_account", "no enabled fake account in the service with id nope"},
		{"disabled account", []string{"--account", "fake-off"}, func(t *testing.T) {
			t.Helper()
			serveFakeService(t, map[string]string{"/api/v1/settings": paceSettings})
		}, "unavailable", "unknown_account", "no enabled fake account in the service with id fake-off"},
		{"the account's own error", nil, func(t *testing.T) {
			t.Helper()
			serveFakeService(t, map[string]string{"/api/v1/settings": paceSettings})
		}, "signed_out", "not_connected", "Sign in first"},
	}
	for _, tc := range cases { //nolint:paralleltest // t.Setenv
		t.Run(tc.name, func(t *testing.T) {
			tc.setup(t)
			args := append([]string{"usage", "fake", "--pace"}, tc.args...)
			code, _, stderr := run(t, args, strings.NewReader(""), keyed)
			if code != 1 || stderr != "fake: "+tc.message+"\n" {
				t.Errorf("text: exit %d, stderr %q", code, stderr)
			}
			code, stdout, _ := run(t, append(args, "--json"), strings.NewReader(""), keyed)
			var doc struct {
				Error struct{ Code, Reason, Message string } `json:"error"`
			}
			if err := json.Unmarshal([]byte(stdout), &doc); err != nil || code != 1 {
				t.Fatalf("json: exit %d, %v, stdout %q", code, err, stdout)
			}
			if doc.Error.Code != tc.code || doc.Error.Reason != tc.reason || doc.Error.Message != tc.message {
				t.Errorf("json error = %+v", doc.Error)
			}
		})
	}
}
