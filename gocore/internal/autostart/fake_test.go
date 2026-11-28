package autostart_test

import (
	"context"
	"strings"
	"sync"

	"github.com/suppressio/aipermiler/gocore/internal/autostart"
)

// fakeRunner records every command and answers from a script keyed on the
// command line's prefix; an unscripted command succeeds with no output.
type fakeRunner struct {
	mu      sync.Mutex
	calls   []string
	answers map[string]fakeAnswer
	// first answers a prefix once, before answers does (a command that fails
	// and then succeeds).
	first map[string]fakeAnswer
}

type fakeAnswer struct {
	out  string
	code int
}

func newFake() *fakeRunner {
	return &fakeRunner{answers: map[string]fakeAnswer{}, first: map[string]fakeAnswer{}}
}

func (f *fakeRunner) answer(prefix, out string, code int) { f.answers[prefix] = fakeAnswer{out, code} }

func (f *fakeRunner) answerOnce(prefix, out string, code int) {
	f.first[prefix] = fakeAnswer{out, code}
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	line := strings.Join(append([]string{name}, args...), " ")
	f.calls = append(f.calls, line)
	for prefix, a := range f.first {
		if strings.HasPrefix(line, prefix) {
			delete(f.first, prefix)
			return a.out, &autostart.ExitError{Command: line, Code: a.code, Stderr: a.out}
		}
	}
	best := ""
	for prefix := range f.answers {
		if strings.HasPrefix(line, prefix) && len(prefix) > len(best) {
			best = prefix
		}
	}
	if best == "" {
		return "", nil
	}
	a := f.answers[best]
	if a.code != 0 {
		return a.out, &autostart.ExitError{Command: line, Code: a.code, Stderr: a.out}
	}
	return a.out, nil
}

func (f *fakeRunner) commands() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}
