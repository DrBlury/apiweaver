package probe

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"testing/synctest"
	"time"
)

func TestParallelCancelsSiblingsOnFailure(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		started := make(chan struct{})
		stopped := make(chan struct{})
		cause := errors.New("dependency unavailable")
		run := Parallel(
			func(ctx context.Context) error {
				close(started)
				<-ctx.Done()
				close(stopped)
				return ctx.Err()
			},
			nil,
			func(context.Context) error {
				<-started
				return cause
			},
		)
		if err := run(context.Background()); !errors.Is(err, cause) {
			t.Fatalf("expected original failure, got %v", err)
		}
		<-stopped
	})
}

func TestParallelWaitsForEveryHealthyCheck(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		slow := func(context.Context) error {
			time.Sleep(time.Second)
			return nil
		}
		started := time.Now()
		if err := Parallel(nil, slow, slow)(context.Background()); err != nil {
			t.Fatal(err)
		}
		if elapsed := time.Since(started); elapsed != time.Second {
			t.Fatalf("expected concurrent checks to finish after 1s, got %v", elapsed)
		}
		if err := Parallel(nil)(context.Background()); err != nil {
			t.Fatalf("empty check group must pass: %v", err)
		}
	})
}

func TestParallelRecoversAfterPanic(t *testing.T) {
	first := true
	run := Parallel(func(context.Context) error {
		if first {
			first = false
			panic("private")
		}
		return nil
	})
	if err := run(t.Context()); !errors.Is(err, ErrPanic) {
		t.Fatalf("expected a safe sentinel, got %v", err)
	}
	if err := run(t.Context()); err != nil {
		t.Fatalf("check slot unavailable after panic: %v", err)
	}
}

func TestProbeCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	calls := 0
	ping := func(context.Context) error {
		calls++
		return nil
	}
	db := &stubDBPinger{}
	client := &stubHTTPClient{}
	for _, check := range []Func{
		Parallel(ping),
		NewPingProbe("kv", ping),
		NewDBPingProbe("db", db),
		NewHTTPProbe("dispatch", http.MethodGet, "https://example.invalid", client),
	} {
		if err := check(ctx); !errors.Is(err, context.Canceled) {
			t.Errorf("pre-cancelled check returned %v", err)
		}
	}
	if calls != 0 || db.lastCtx != nil || client.lastReq != nil {
		t.Fatal("check was called after cancellation")
	}
	ctx, cancel = context.WithCancel(t.Context())
	defer cancel()
	check := NewPingProbe("kv", func(context.Context) error {
		cancel()
		return nil
	})
	if err := check(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("expected cancellation instead of late success, got %v", err)
	}
}
