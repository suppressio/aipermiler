package service

import "sync"

// WorkGroup tracks the work a request starts and does not wait for (a
// login, #364), so a stop can wait for it. Unlike a bare sync.WaitGroup it
// refuses work once Wait has begun: net/http's Close does not wait for the
// handlers, so one may still try to start work while the stop waits.
type WorkGroup struct {
	mu     sync.Mutex
	closed bool
	wg     sync.WaitGroup
}

// Go runs f in a goroutine the group waits for; false, without running f,
// once Wait has begun.
func (g *WorkGroup) Go(f func()) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.closed {
		return false
	}
	g.wg.Go(f)
	return true
}

// Wait closes the group to new work and waits for what runs.
func (g *WorkGroup) Wait() {
	g.mu.Lock()
	g.closed = true
	g.mu.Unlock()
	g.wg.Wait()
}
