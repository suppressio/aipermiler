package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/config"
	"github.com/suppressio/aipermiler/gocore/internal/service"
	"github.com/suppressio/aipermiler/gocore/internal/usage"
)

// paceTimeout bounds one request to the service's loopback API.
const paceTimeout = 10 * time.Second

// serviceAccount is the part of GET /api/v1/settings needed to resolve a
// provider name to an account id (#489).
type serviceAccount struct {
	ID       string `json:"id"`
	Provider string `json:"provider"`
	Label    string `json:"label"`
	Enabled  bool   `json:"enabled"`
}

type serviceSettings struct {
	Accounts []serviceAccount `json:"accounts"`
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
	Judgement   *struct {
		Verdict string `json:"verdict"`
	} `json:"judgement"`
}

type snapshotDoc struct {
	Provider string `json:"provider"`
	Pacing   struct {
		Windows []snapshotWindow `json:"windows"`
	} `json:"pacing"`
}

// serviceEndpoint is what a client needs from api.json.
type serviceEndpoint struct {
	baseURL string
	token   string
}

// readServiceEndpoint reads api.json from the core's config folder.
func readServiceEndpoint() (serviceEndpoint, error) {
	dir, err := config.Dir()
	if err != nil {
		return serviceEndpoint{}, fmt.Errorf("config folder: %w", err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "api.json"))
	if err != nil {
		return serviceEndpoint{}, fmt.Errorf("service not running (api.json not found)")
	}
	var info service.Info
	if json.Unmarshal(raw, &info) != nil || info.Port < 1 || info.Port > 65535 || info.Token == "" {
		return serviceEndpoint{}, fmt.Errorf("service not running (api.json not readable)")
	}
	return serviceEndpoint{
		baseURL: "http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(info.Port)),
		token:   info.Token,
	}, nil
}

// serviceGet calls one GET endpoint of the service's loopback API.
func serviceGet(ctx context.Context, ep serviceEndpoint, route string, out any) error {
	ctx, cancel := context.WithTimeout(ctx, paceTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep.baseURL+route, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+ep.token)
	resp, err := (&http.Client{Transport: &http.Transport{DisableKeepAlives: true}}).Do(req)
	if err != nil {
		return fmt.Errorf("service not reachable: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode == http.StatusUnauthorized {
		return fmt.Errorf("service refused the token")
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("service answered %d", resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}

// resolveAccount finds the first enabled account of the provider in the
// service's settings. With several accounts of the same provider the first
// enabled one wins (docs/CORE-CLI.md, #489).
func resolveAccount(ctx context.Context, ep serviceEndpoint, provider string) (serviceAccount, error) {
	var settings serviceSettings
	if err := serviceGet(ctx, ep, "/api/v1/settings", &settings); err != nil {
		return serviceAccount{}, err
	}
	for _, a := range settings.Accounts {
		if a.Provider == provider && a.Enabled {
			return a, nil
		}
	}
	return serviceAccount{}, fmt.Errorf("no enabled %s account in the service", provider)
}

// runPace is `usage <provider> --pace`: it reads the pacing snapshot the
// service already computes (#489), never recomputing it. The service stays
// the single pacing authority; without one the command fails.
func runPace(env Env, cmd providerCommand) int {
	ctx, cancel := context.WithTimeout(context.Background(), cmd.timeout)
	defer cancel()

	ep, err := readServiceEndpoint()
	if err != nil {
		return paceError(env, cmd, err)
	}
	account, err := resolveAccount(ctx, ep, cmd.provider.ID())
	if err != nil {
		return paceError(env, cmd, err)
	}
	route := "/api/v1/accounts/" + account.ID + "/snapshot"

	if cmd.json {
		// Pass the snapshot through as the service returned it: the CLI never
		// reshapes the pacing document (#489).
		var raw json.RawMessage
		if err := serviceGet(ctx, ep, route, &raw); err != nil {
			return paceError(env, cmd, err)
		}
		return outputResult(env, writeJSON(env.Stdout, raw), ExitOK)
	}

	var snap snapshotDoc
	if err := serviceGet(ctx, ep, route, &snap); err != nil {
		return paceError(env, cmd, err)
	}
	return outputResult(env, renderPaceText(env.Stdout, cmd.provider.DisplayName(), account, snap), ExitOK)
}

// paceError writes a clear "service not running" error for --pace (#489).
func paceError(env Env, cmd providerCommand, err error) int {
	msg := "service not running: " + err.Error()
	if cmd.json {
		return outputResult(env, usage.WriteError(env.Stdout, cmd.provider.ID(), &usage.Error{
			Code:    usage.CodeUnavailable,
			Reason:  "service_not_running",
			Message: msg,
		}), ExitProviderError)
	}
	_, _ = fmt.Fprintf(env.Stderr, "%s: %s\n", cmd.provider.ID(), msg)
	return ExitProviderError
}

// renderPaceText writes a concise pacing summary: target, ceiling, trend and
// pace per window (#489).
func renderPaceText(w io.Writer, displayName string, account serviceAccount, snap snapshotDoc) error {
	label := account.Label
	if label == "" {
		label = account.ID
	}
	if _, err := fmt.Fprintf(w, "%s (%s)\n", displayName, label); err != nil {
		return err
	}
	for _, win := range snap.Pacing.Windows {
		var parts []string
		if win.Used != nil {
			parts = append(parts, fmt.Sprintf("used %.0f%%", *win.Used))
		}
		if win.Target != nil {
			parts = append(parts, fmt.Sprintf("target %.1f", *win.Target))
		}
		if win.Ceiling != nil {
			parts = append(parts, fmt.Sprintf("ceiling %.1f", *win.Ceiling))
		}
		if win.Trend != nil {
			parts = append(parts, "trend "+*win.Trend)
		}
		if win.InstantPace != nil {
			parts = append(parts, fmt.Sprintf("pace %.1f/h", *win.InstantPace))
		} else if win.PacePercent != nil {
			parts = append(parts, fmt.Sprintf("pace %.0f%%", *win.PacePercent))
		}
		if win.Judgement != nil && win.Judgement.Verdict != "" {
			parts = append(parts, win.Judgement.Verdict)
		}
		if _, err := fmt.Fprintf(w, "  %s: %s\n", win.ID, strings.Join(parts, "  ")); err != nil {
			return err
		}
	}
	return nil
}

// writeJSON writes one JSON document followed by a newline.
func writeJSON(w io.Writer, raw json.RawMessage) error {
	_, err := w.Write(append(raw, '\n'))
	return err
}
