package runtime

import (
	"context"
	"testing"
	"time"

	"trpc.group/trpc-go/trpc-go/errs"
)

func TestRecoveryServerFilterConvertsPanic(t *testing.T) {
	_, err := RecoveryServerFilter(context.Background(), nil, func(ctx context.Context, req interface{}) (interface{}, error) {
		panic("boom")
	})
	if err == nil {
		t.Fatal("expected error")
	}
	if errs.Code(err) != errs.RetServerSystemErr {
		t.Fatalf("code %v err %v", errs.Code(err), err)
	}
}

func TestRecoveryServerFilterPassesThrough(t *testing.T) {
	rsp, err := RecoveryServerFilter(context.Background(), "in", func(ctx context.Context, req interface{}) (interface{}, error) {
		return "out", nil
	})
	if err != nil || rsp != "out" {
		t.Fatalf("rsp=%v err=%v", rsp, err)
	}
}

func TestGroupShutdownDrainsWorkers(t *testing.T) {
	g := NewGroup(context.Background())
	started := make(chan struct{})
	g.Go("wait", func(ctx context.Context) {
		close(started)
		<-ctx.Done()
	})
	<-started
	if err := g.Shutdown(2 * time.Second); err != nil {
		t.Fatal(err)
	}
}

func TestGroupShutdownTimeout(t *testing.T) {
	g := NewGroup(context.Background())
	block := make(chan struct{})
	g.Go("stuck", func(ctx context.Context) {
		<-block
	})
	err := g.Shutdown(50 * time.Millisecond)
	close(block)
	if err == nil {
		t.Fatal("expected timeout")
	}
}

func TestGoSafeRecovers(t *testing.T) {
	done := make(chan struct{})
	GoSafe("panic-worker", func() {
		defer close(done)
		panic("worker boom")
	})
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("worker did not finish")
	}
}
