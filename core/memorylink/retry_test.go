package memorylink

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

func remotePlugin() []plugin.Plugin {
	return []plugin.Plugin{{
		Manifest: contracts.Manifest{Category: contracts.CategoryMemory},
		Memory:   func(context.Context, contracts.PluginConfig) (memory.Memory, error) { return nil, nil },
	}}
}

func fastClock(r *Resolver, now func() time.Time) {
	r.now = now
	r.sleep = func(time.Duration) <-chan time.Time {
		ch := make(chan time.Time, 1)
		ch <- time.Time{}
		return ch
	}
}

func TestRemoteResolveRetriesThenSucceeds(t *testing.T) {
	r := testResolver(t, true, "")
	frozen := time.Unix(0, 0)
	fastClock(r, func() time.Time { return frozen })

	want := &stubMem{}
	var calls int
	r.dialMemory = func(context.Context) (memory.Memory, error) {
		calls++
		if calls <= 2 {
			return nil, errors.New("transient")
		}
		return want, nil
	}

	got, _, err := r.Memory(context.Background(), remotePlugin(), func(string) string { return "" })
	if err != nil {
		t.Fatalf("expected success within the retry budget, got %v", err)
	}
	if got != memory.Memory(want) {
		t.Fatalf("got %v, want the dialed memory", got)
	}
	if calls != 3 {
		t.Fatalf("expected 3 attempts (2 fail, 1 succeed), got %d", calls)
	}
}

func TestRemoteResolveExhaustsAttemptsAndWarns(t *testing.T) {
	r := testResolver(t, true, "")
	frozen := time.Unix(0, 0)
	fastClock(r, func() time.Time { return frozen })
	var buf bytes.Buffer
	r.log = obs.NewLogger(&buf, slog.LevelDebug)

	var calls int
	r.dialMemory = func(context.Context) (memory.Memory, error) {
		calls++
		return nil, context.DeadlineExceeded
	}

	got, _, err := r.Memory(context.Background(), remotePlugin(), func(string) string { return "" })
	if got != nil {
		t.Fatalf("expected nil memory on give-up, got %v", got)
	}
	var rre *ResolveError
	if !errors.As(err, &rre) {
		t.Fatalf("expected *ResolveError, got %T: %v", err, err)
	}
	if calls != r.retryAttempts {
		t.Fatalf("expected %d attempts, got %d", r.retryAttempts, calls)
	}
	out := buf.String()
	if !strings.Contains(out, "level=WARN") || !strings.Contains(out, "remote memory gave up") {
		t.Fatalf("expected a warn record saying the remote memory gave up, got %q", out)
	}
}

func TestRemoteResolveStopsAtBudget(t *testing.T) {
	r := testResolver(t, true, "")
	r.retryAttempts = 100
	r.retryBudget = 10 * time.Second
	tick := time.Unix(0, 0)
	fastClock(r, func() time.Time { tick = tick.Add(6 * time.Second); return tick })

	var calls int
	r.dialMemory = func(context.Context) (memory.Memory, error) {
		calls++
		return nil, errors.New("down")
	}

	_, _, err := r.Memory(context.Background(), remotePlugin(), func(string) string { return "" })
	var rre *ResolveError
	if !errors.As(err, &rre) {
		t.Fatalf("expected *ResolveError, got %v", err)
	}
	if calls >= r.retryAttempts {
		t.Fatalf("budget should stop retries well before the attempt cap, got %d calls", calls)
	}
}

func TestLocalResolveSkipsRetrySeam(t *testing.T) {
	r := testResolver(t, false, "")
	var calls int
	r.dialMemory = func(context.Context) (memory.Memory, error) {
		calls++
		return &stubMem{}, nil
	}
	want := &stubMem{}
	_, _, err := r.Memory(context.Background(), []plugin.Plugin{{
		Manifest: contracts.Manifest{Category: contracts.CategoryMemory},
		Memory:   func(context.Context, contracts.PluginConfig) (memory.Memory, error) { return want, nil },
	}}, func(string) string { return "" })
	if err != nil {
		t.Fatalf("local resolve: %v", err)
	}
	if calls != 0 {
		t.Fatalf("local path must not call the remote retry seam, got %d calls", calls)
	}
}

func TestRemoteResolveDoesNotTryAgainOnceItsCallerIsGone(t *testing.T) {
	r := testResolver(t, true, "")
	ctx, cancel := context.WithCancel(t.Context())
	r.sleep = func(time.Duration) <-chan time.Time {
		cancel()
		return nil
	}
	refusal := errors.New("transient")
	var calls int
	r.dialMemory = func(context.Context) (memory.Memory, error) {
		calls++
		return nil, refusal
	}
	if _, _, err := r.Memory(ctx, remotePlugin(), func(string) string { return "" }); !errors.Is(err, refusal) || calls != 1 {
		t.Fatalf("Memory = %v after %d attempt(s), want the first failure and no attempt for a caller that left", err, calls)
	}
}
