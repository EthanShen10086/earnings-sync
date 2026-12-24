// Package runtime holds process lifecycle helpers: panic recovery and graceful drain.
package runtime

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"

	"trpc.group/trpc-go/trpc-go/errs"
	"trpc.group/trpc-go/trpc-go/filter"
	"trpc.group/trpc-go/trpc-go/log"
)

const recoveryFilterName = "earnings-recovery"

func init() {
	filter.Register(recoveryFilterName, RecoveryServerFilter, nil)
}

// RecoveryFilterName is registered on the tRPC server filter chain.
func RecoveryFilterName() string { return recoveryFilterName }

// RecoveryServerFilter converts panics into errs.RetServerSystemErr.
func RecoveryServerFilter(ctx context.Context, req interface{}, next filter.ServerHandleFunc) (rsp interface{}, err error) {
	defer func() {
		if rec := recover(); rec != nil {
			log.ErrorContextf(ctx, "trpc panic recovered: %v", rec)
			rsp = nil
			err = errs.New(errs.RetServerSystemErr, "internal server error")
		}
	}()
	return next(ctx, req)
}

// GoSafe runs fn in a goroutine and recovers panics so a worker cannot crash the process.
func GoSafe(name string, fn func()) {
	go func() {
		defer func() {
			if rec := recover(); rec != nil {
				log.Errorf("goroutine %s panic recovered: %v", name, rec)
			}
		}()
		fn()
	}()
}

// Group tracks background workers and drains them on shutdown.
type Group struct {
	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// NewGroup returns a worker group whose context cancels on Shutdown or parent cancel.
func NewGroup(parent context.Context) *Group {
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithCancel(parent)
	return &Group{ctx: ctx, cancel: cancel}
}

// Context is cancelled when Shutdown begins.
func (g *Group) Context() context.Context { return g.ctx }

// Go starts a recovered background worker.
func (g *Group) Go(name string, fn func(context.Context)) {
	g.wg.Add(1)
	GoSafe(name, func() {
		defer g.wg.Done()
		fn(g.ctx)
	})
}

// Shutdown cancels workers and waits up to timeout.
func (g *Group) Shutdown(timeout time.Duration) error {
	g.cancel()
	done := make(chan struct{})
	go func() {
		g.wg.Wait()
		close(done)
	}()
	if timeout <= 0 {
		timeout = 15 * time.Second
	}
	select {
	case <-done:
		return nil
	case <-time.After(timeout):
		return fmt.Errorf("background workers did not drain within %s", timeout)
	}
}

// NotifyContext cancels when SIGINT or SIGTERM arrives.
func NotifyContext(parent context.Context) (context.Context, context.CancelFunc) {
	if parent == nil {
		parent = context.Background()
	}
	return signal.NotifyContext(parent, os.Interrupt, syscall.SIGTERM)
}
