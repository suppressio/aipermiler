package service_test

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/service"
)

func probe(t *testing.T, dir string) service.Probe {
	t.Helper()
	p, err := service.ProbeService(t.Context(), dir)
	if err != nil {
		t.Fatalf("ProbeService: %v", err)
	}
	return p
}

func TestProbeWithNothingRunning(t *testing.T) {
	t.Parallel()
	if p := probe(t, filepath.Join(t.TempDir(), "missing")); p != (service.Probe{}) {
		t.Errorf("no folder: %+v", p)
	}
	dir := t.TempDir()
	// A stale api.json with a free lock is no service.
	fakeService(t, dir, "stale")
	if p := probe(t, dir); p != (service.Probe{}) {
		t.Errorf("stale api.json: %+v", p)
	}
}

func TestProbeOfARunningService(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	r := start(t, dir)
	p := probe(t, dir)
	if !p.Running || !p.Answering || p.Port != r.info.Port || p.Version != r.info.Version {
		t.Errorf("probe = %+v, info = %+v", p, r.info)
	}
}

func TestProbeOfAServiceThatDoesNotAnswerYet(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	lock, err := service.AcquireLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = lock.Release() })
	if p := probe(t, dir); !p.Running || p.Answering {
		t.Errorf("lock held, no api.json: %+v", p)
	}
	// An api.json whose server refuses the token: running, not answering.
	_, info := fakeServer(t, "other")
	info.Token = "wrong"
	if err := service.WriteInfo(dir, info); err != nil {
		t.Fatal(err)
	}
	if p := probe(t, dir); !p.Running || p.Answering {
		t.Errorf("refused token: %+v", p)
	}
}

func TestWaitAnswering(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if _, ok := service.WaitAnswering(t.Context(), dir, 200*time.Millisecond); ok {
		t.Error("nothing running answered")
	}
	type result struct {
		p  service.Probe
		ok bool
	}
	done := make(chan result, 1)
	go func() {
		p, ok := service.WaitAnswering(t.Context(), dir, 5*time.Second)
		done <- result{p, ok}
	}()
	time.Sleep(100 * time.Millisecond)
	start(t, dir)
	if got := <-done; !got.ok || !got.p.Answering {
		t.Errorf("WaitAnswering = %+v", got)
	}
}

// A probe (or a stop) holds the lock for an instant: a serve starting in that
// instant waits for it instead of exiting 3 (systemd would not restart it).
func TestRunWaitsForALockHeldForAnInstant(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	lock, err := service.AcquireLock(dir)
	if err != nil {
		t.Fatal(err)
	}
	go func() {
		time.Sleep(60 * time.Millisecond)
		_ = lock.Release()
	}()
	start(t, dir)
}
