// Package lifecycle coordinates background workers and graceful shutdown.
package lifecycle

import (
	"context"
	"fmt"
	"runtime/debug"
	"sync"
	"sync/atomic"

	"github.com/EthanShen10086/earnings-sync/internal/redact"
)

// Group tracks readiness and background goroutines.
type Group struct {
	ready  atomic.Bool
	mu     sync.Mutex
	cancel context.CancelFunc
	ctx    context.Context
	wg     sync.WaitGroup
	logf   func(format string, args ...any)
}

// New returns a Group whose worker context is derived from parent.
func New(parent context.Context, logf func(format string, args ...any)) *Group {
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	g := &Group{cancel: cancel, ctx: ctx, logf: logf}
	g.ready.Store(true)
	return g
}

// Context is cancelled when Shutdown begins.
func (g *Group) Context() context.Context {
	if g == nil {
		return context.Background()
	}
	return g.ctx
}

// Ready reports whether the process should accept traffic.
func (g *Group) Ready() bool {
	if g == nil {
		return true
	}
	return g.ready.Load()
}

// SetReady updates the readiness flag (used by tests and shutdown).
func (g *Group) SetReady(v bool) {
	if g == nil {
		return
	}
	g.ready.Store(v)
}

// Go runs fn in a recovered background goroutine.
func (g *Group) Go(name string, fn func(ctx context.Context)) {
	if g == nil || fn == nil {
		return
	}
	g.wg.Add(1)
	go func() {
		defer g.wg.Done()
		defer g.recover(name)
		fn(g.ctx)
	}()
}

func (g *Group) recover(name string) {
	if rec := recover(); rec != nil {
		msg := redact.String(fmt.Sprint(rec))
		stack := redact.String(string(debug.Stack()))
		if g.logf != nil {
			g.logf("background panic recovered name=%s panic=%s stack=%s", name, msg, stack)
		}
	}
}

// Shutdown marks the process unready, cancels workers, and waits until they
// exit or ctx is done.
func (g *Group) Shutdown(ctx context.Context) error {
	if g == nil {
		return nil
	}
	g.ready.Store(false)
	g.mu.Lock()
	cancel := g.cancel
	g.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	done := make(chan struct{})
	go func() {
		g.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
