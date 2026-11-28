package service

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"
)

// Probe is what the service itself says about whether it runs: a core started
// by hand counts as much as one the OS's manager started (`service status`).
type Probe struct {
	// Running: some process holds the service's lock.
	Running bool
	// Answering: the instance api.json names answered /health with its token.
	Answering bool
	Version   string
	Port      int
}

const probeTimeout = 2 * time.Second

// ProbeService reads the lock, then asks the instance api.json names for
// /health, at 127.0.0.1 only. Without a config folder nothing ever ran: it is
// not created.
//
// An answer comes first and settles it; only without one is the lock taken for
// an instant (a serve starting then waits for it, lockGrace), to tell a
// service that is starting, stopping or stuck from no service.
func ProbeService(ctx context.Context, dir string) (Probe, error) {
	if _, err := os.Stat(dir); errors.Is(err, os.ErrNotExist) {
		return Probe{}, nil
	}
	if p, ok := askHealth(ctx, dir); ok {
		return p, nil
	}
	free, err := lockIsFree(dir)
	if err != nil || free {
		return Probe{}, err
	}
	return Probe{Running: true}, nil
}

// askHealth asks the instance api.json names; a stale file names a dead port
// or another token, so only an answer counts.
func askHealth(ctx context.Context, dir string) (Probe, bool) {
	raw, err := os.ReadFile(filepath.Join(dir, infoName)) //nolint:gosec // dir is the core's own config folder
	if err != nil {
		return Probe{}, false
	}
	var info Info
	if json.Unmarshal(raw, &info) != nil || info.Port < 1 || info.Port > 65535 || info.Token == "" {
		return Probe{}, false
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	url := "http://" + net.JoinHostPort("127.0.0.1", strconv.Itoa(info.Port)) + "/api/v1/health"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Probe{}, false
	}
	req.Header.Set("Authorization", "Bearer "+info.Token)
	resp, err := (&http.Client{Transport: &http.Transport{DisableKeepAlives: true}}).Do(req)
	if err != nil {
		return Probe{}, false
	}
	defer func() { _ = resp.Body.Close() }()
	var health struct {
		Version string `json:"version"`
	}
	if resp.StatusCode != http.StatusOK || json.NewDecoder(resp.Body).Decode(&health) != nil {
		return Probe{}, false
	}
	return Probe{Running: true, Answering: true, Version: health.Version, Port: info.Port}, true
}

// WaitAnswering asks until the service answers or the time is up. It never
// takes the lock: it runs right after a start, while the new serve takes it.
func WaitAnswering(ctx context.Context, dir string, timeout time.Duration) (Probe, bool) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		if p, ok := askHealth(ctx, dir); ok {
			return p, true
		}
		select {
		case <-ctx.Done():
			return Probe{}, false
		case <-ticker.C:
		}
	}
}
