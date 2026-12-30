package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/config"
	"github.com/suppressio/aipermiler/gocore/internal/service"
	"github.com/suppressio/aipermiler/gocore/internal/usage"
)

const (
	// paceTimeout bounds one request to the service's loopback API.
	paceTimeout = 10 * time.Second
	// maxPaceBody is far above any settings or snapshot document.
	maxPaceBody = 8 << 20

	reasonServiceNotRunning = "service_not_running"
	reasonUnknownAccount    = "unknown_account"
)

// serviceAccount is the part of GET /api/v1/settings needed to resolve a
// provider name to an account id (#489).
type serviceAccount struct {
	ID       string `json:"id"`
	Provider string `json:"provider"`
	Label    string `json:"label"`
	Enabled  bool   `json:"enabled"`
}

// snapshotWindow is the pacing part of one window of GET /api/v1/accounts/{id}/snapshot.
type snapshotWindow struct {
	ID          string   `json:"id"`
	Used        *float64 `json:"used"`
	Target      *float64 `json:"target"`
	Ceiling     *float64 `json:"ceiling"`
	Trend       *string  `json:"trend"`
	InstantPace *float64 `json:"instantPace"`
	PacePercent *float64 `json:"pacePercent"`
	Judgement   struct {
		Verdict string `json:"verdict"`
	} `json:"judgement"`
}

type snapshotDoc struct {
	Stale  bool `json:"stale"`
	Pacing struct {
		Windows []snapshotWindow `json:"windows"`
	} `json:"pacing"`
}

// serviceEndpoint is what a client needs from api.json.
type serviceEndpoint struct {
	baseURL string
	token   string
}

func serviceNotRunning() *usage.Error {
	return &usage.Error{Code: usage.CodeUnavailable, Reason: reasonServiceNotRunning, Message: "service not running"}
}

// readServiceEndpoint reads api.json, which a running service keeps in the
// core's config folder.
func readServiceEndpoint() (serviceEndpoint, error) {
	dir, err := config.Dir()
	if err != nil {
		return serviceEndpoint{}, err
	}
	raw, err := os.ReadFile(filepath.Join(dir, "api.json"))
	if errors.Is(err, os.ErrNotExist) {
		return serviceEndpoint{}, serviceNotRunning()
	}
	if err != nil {
		return serviceEndpoint{}, err
	}
	var info service.Info
	if json.Unmarshal(raw, &info) != nil || info.Port < 1 || info.Port > 65535 || info.Token == "" {
		return serviceEndpoint{}, errors.New("the service's api.json is not readable")
	}
	return serviceEndpoint{"http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(info.Port)), info.Token}, nil
}

// get returns the document of one GET route. An error document of the service
// (an account not read yet, signed out...) is returned as that error.
func (ep serviceEndpoint) get(ctx context.Context, route string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(ctx, paceTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep.baseURL+route, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+ep.token)
	// Its own transport: no proxy from the environment on a loopback call.
	resp, err := (&http.Client{Transport: &http.Transport{DisableKeepAlives: true}}).Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, serviceNotRunning() // a stale api.json names a dead port
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxPaceBody))
	if err != nil {
		return nil, fmt.Errorf("read the service's answer: %w", err)
	}
	if resp.StatusCode == http.StatusOK {
		return body, nil
	}
	// `usage` is for exit 2 only: here the request is the CLI's own, not the user's.
	if doc, err := usage.ParseDocument(body); err == nil && doc.Err != nil && doc.Err.Code != usage.CodeUsage {
		return nil, doc.Err
	}
	return nil, fmt.Errorf("the service answered HTTP %d", resp.StatusCode)
}

// resolveAccount finds the account to show in the service's settings: the one
// with the given id, or without an id the provider's first enabled one.
func resolveAccount(ctx context.Context, ep serviceEndpoint, provider, id string) (serviceAccount, error) {
	body, err := ep.get(ctx, "/api/v1/settings")
	if err != nil {
		return serviceAccount{}, err
	}
	var settings struct {
		Accounts []serviceAccount `json:"accounts"`
	}
	if err := json.Unmarshal(body, &settings); err != nil {
		return serviceAccount{}, errors.New("the service's settings are not readable")
	}
	for _, a := range settings.Accounts {
		if a.Provider == provider && a.Enabled && (id == "" || a.ID == id) {
			return a, nil
		}
	}
	message := "no enabled " + provider + " account in the service"
	if id != "" {
		message += " with id " + id
	}
	return serviceAccount{}, &usage.Error{Code: usage.CodeUnavailable, Reason: reasonUnknownAccount, Message: message}
}

// runPace is `usage <provider> --pace`: it prints the pacing snapshot the
// service computes (#489). The service stays the only pacing authority: the CLI
// never recomputes it, and without a service the command fails.
func runPace(env Env, cmd providerCommand) int {
	ctx, cancel := context.WithTimeout(context.Background(), cmd.timeout)
	defer cancel()
	ep, err := readServiceEndpoint()
	if err != nil {
		return providerFailure(env, cmd, err, "")
	}
	account, err := resolveAccount(ctx, ep, cmd.provider.ID(), cmd.account)
	if err != nil {
		return providerFailure(env, cmd, err, "")
	}
	body, err := ep.get(ctx, "/api/v1/accounts/"+url.PathEscape(account.ID)+"/snapshot")
	if err != nil {
		return providerFailure(env, cmd, err, "")
	}
	if cmd.json {
		_, err := env.Stdout.Write(body)
		return outputResult(env, err, ExitOK)
	}
	var snap snapshotDoc
	if err := json.Unmarshal(body, &snap); err != nil {
		return providerFailure(env, cmd, errors.New("the service's snapshot is not readable"), "")
	}
	return outputResult(env, renderPaceText(env.Stdout, cmd.provider.DisplayName(), account, snap), ExitOK)
}

// renderPaceText writes one line per window. Target, ceiling and the instant
// pace are percentage points per hour (D-3.11..D-3.13); pace is the percentage
// the widget shows for day-based windows.
func renderPaceText(w io.Writer, displayName string, account serviceAccount, snap snapshotDoc) error {
	label := account.Label
	if label == "" {
		label = account.ID
	}
	stale := ""
	if snap.Stale {
		stale = " · stale"
	}
	var out strings.Builder
	fmt.Fprintf(&out, "%s (%s)%s\n", displayName, label, stale)
	for _, win := range snap.Pacing.Windows {
		var parts []string
		add := func(format string, value *float64) {
			if value != nil {
				parts = append(parts, fmt.Sprintf(format, *value))
			}
		}
		add("used %.0f%%", win.Used)
		add("target %.1f/h", win.Target)
		add("ceiling %.1f/h", win.Ceiling)
		add("now %.1f/h", win.InstantPace)
		if win.Trend != nil {
			parts = append(parts, "trend "+*win.Trend)
		}
		add("pace %.0f%%", win.PacePercent)
		if win.Judgement.Verdict != "" {
			parts = append(parts, win.Judgement.Verdict)
		}
		fmt.Fprintf(&out, "  %s: %s\n", win.ID, strings.Join(parts, "  "))
	}
	_, err := io.WriteString(w, out.String())
	return err
}
