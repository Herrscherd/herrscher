package host

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/health"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

func remotePlugin() []contracts.Plugin {
	return []contracts.Plugin{{
		Manifest: contracts.Manifest{Category: contracts.CategoryMemory},
		Memory:   func(context.Context, contracts.PluginConfig) (contracts.Memory, error) { return nil, nil },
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
	r := newResolver(clitext.NewMessages(), true, "")
	frozen := time.Unix(0, 0)
	fastClock(r, func() time.Time { return frozen })

	want := &stubMem{}
	var calls int
	r.dialMemory = func(context.Context) (contracts.Memory, error) {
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
	if got != contracts.Memory(want) {
		t.Fatalf("got %v, want the dialed memory", got)
	}
	if calls != 3 {
		t.Fatalf("expected 3 attempts (2 fail, 1 succeed), got %d", calls)
	}
}

func TestRemoteResolveExhaustsAttemptsAndWarns(t *testing.T) {
	r := newResolver(clitext.NewMessages(), true, "")
	frozen := time.Unix(0, 0)
	fastClock(r, func() time.Time { return frozen })
	var buf bytes.Buffer
	r.SetLogger(obs.NewLogger(&buf, slog.LevelDebug))

	var calls int
	r.dialMemory = func(context.Context) (contracts.Memory, error) {
		calls++
		return nil, context.DeadlineExceeded
	}

	got, _, err := r.Memory(context.Background(), remotePlugin(), func(string) string { return "" })
	if got != nil {
		t.Fatalf("expected nil memory on give-up, got %v", got)
	}
	var rre *RemoteResolveError
	if !errors.As(err, &rre) {
		t.Fatalf("expected *RemoteResolveError, got %T: %v", err, err)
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
	r := newResolver(clitext.NewMessages(), true, "")
	r.retryAttempts = 100
	r.retryBudget = 10 * time.Second
	tick := time.Unix(0, 0)
	fastClock(r, func() time.Time { tick = tick.Add(6 * time.Second); return tick })

	var calls int
	r.dialMemory = func(context.Context) (contracts.Memory, error) {
		calls++
		return nil, errors.New("down")
	}

	_, _, err := r.Memory(context.Background(), remotePlugin(), func(string) string { return "" })
	var rre *RemoteResolveError
	if !errors.As(err, &rre) {
		t.Fatalf("expected *RemoteResolveError, got %v", err)
	}
	if calls >= r.retryAttempts {
		t.Fatalf("budget should stop retries well before the attempt cap, got %d calls", calls)
	}
}

func TestRemoteResolveRecordsMetricsOnHealth(t *testing.T) {
	h := health.NewHealth(time.Unix(0, 0))
	r := newResolver(clitext.NewMessages(), true, "")
	r.SetMetrics(h.Metrics())
	frozen := time.Unix(0, 0)
	fastClock(r, func() time.Time { return frozen })
	r.dialMemory = func(context.Context) (contracts.Memory, error) {
		return nil, context.DeadlineExceeded
	}

	_, _, memErr := r.Memory(context.Background(), remotePlugin(), func(string) string { return "" })
	obs.LogCleanup(memErr)

	m := h.Snapshot(time.Unix(1, 0), 30*time.Second).Metrics
	if m.RemoteAttempts != int64(r.retryAttempts) {
		t.Fatalf("remote attempts = %d, want %d", m.RemoteAttempts, r.retryAttempts)
	}
	if m.RemoteFailures != 1 {
		t.Fatalf("remote failures = %d, want 1", m.RemoteFailures)
	}
	if m.RemoteLatency.Count < 1 {
		t.Fatalf("expected at least one remote latency sample, got %d", m.RemoteLatency.Count)
	}
}

func TestLocalResolveSkipsRetrySeam(t *testing.T) {
	r := newResolver(clitext.NewMessages(), false, "")
	var calls int
	r.dialMemory = func(context.Context) (contracts.Memory, error) {
		calls++
		return &stubMem{}, nil
	}
	want := &stubMem{}
	_, _, err := r.Memory(context.Background(), []contracts.Plugin{{
		Manifest: contracts.Manifest{Category: contracts.CategoryMemory},
		Memory:   func(context.Context, contracts.PluginConfig) (contracts.Memory, error) { return want, nil },
	}}, func(string) string { return "" })
	if err != nil {
		t.Fatalf("local resolve: %v", err)
	}
	if calls != 0 {
		t.Fatalf("local path must not call the remote retry seam, got %d calls", calls)
	}
}

func TestRemoteResolveDoesNotTryAgainOnceItsCallerIsGone(t *testing.T) {
	r := newResolver(clitext.NewMessages(), true, "")
	r.SetLogger(slog.New(slog.DiscardHandler))
	ctx, cancel := context.WithCancel(t.Context())
	r.sleep = func(time.Duration) <-chan time.Time {
		cancel()
		return nil
	}
	refusal := errors.New("transient")
	var calls int
	r.dialMemory = func(context.Context) (contracts.Memory, error) {
		calls++
		return nil, refusal
	}
	if _, _, err := r.Memory(ctx, remotePlugin(), func(string) string { return "" }); !errors.Is(err, refusal) || calls != 1 {
		t.Fatalf("Memory = %v after %d attempt(s), want the first failure and no attempt for a caller that left", err, calls)
	}
}
