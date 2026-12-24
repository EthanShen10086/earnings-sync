package lifecycle

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func TestShutdownDrainsWorkersAndClearsReady(t *testing.T) {
	g := New(context.Background(), nil)
	if !g.Ready() {
		t.Fatal("expected ready")
	}
	var ran atomic.Bool
	started := make(chan struct{})
	g.Go("slow", func(ctx context.Context) {
		close(started)
		<-ctx.Done()
		ran.Store(true)
	})
	<-started
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := g.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	if g.Ready() {
		t.Fatal("ready should be false after shutdown")
	}
	if !ran.Load() {
		t.Fatal("worker did not observe cancel")
	}
}

func TestGoRecoversPanic(t *testing.T) {
	var logged atomic.Bool
	g := New(context.Background(), func(format string, args ...any) {
		logged.Store(true)
	})
	done := make(chan struct{})
	g.Go("boom", func(ctx context.Context) {
		defer close(done)
		panic("secret token=abc")
	})
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("panic worker did not finish")
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if err := g.Shutdown(ctx); err != nil {
		t.Fatal(err)
	}
	if !logged.Load() {
		t.Fatal("expected panic log")
	}
}
