package presence

import (
	"context"
	"io"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
	"github.com/Herrscherd/herrscher/core/internal/warnsink"
)

const (
	rigGrace  = 5 * time.Second
	waitGuard = 30 * time.Second
)

type rig struct {
	*Keeper

	records *recordBook
	bridges *bridgeStub
	around  *followers
}

type rigSetup struct {
	Needs

	out io.Writer
}

func newRig(t *testing.T, adjust ...func(*rigSetup)) *rig {
	t.Helper()
	records := &recordBook{sessions: make(map[string]Session), rooms: make(map[string][]*testRoom)}
	bridges := &bridgeStub{}
	around := &followers{}
	return &rig{Keeper: newKeeper(t, records, bridges, around, adjust), records: records, bridges: bridges, around: around}
}

func newKeeper(t *testing.T, records *recordBook, bridges *bridgeStub, around *followers, adjust []func(*rigSetup)) *Keeper {
	t.Helper()
	setup := rigSetup{out: io.Discard, Needs: Needs{
		Sessions:         records,
		Bridges:          bridges,
		Surroundings:     around,
		Messages:         clitext.NewMessages(),
		SessionLanguage:  func(string) i18n.Language { return i18n.English },
		OperatorLanguage: func() i18n.Language { return i18n.English },
		Log:              slog.New(slog.DiscardHandler),
		Grace:            rigGrace,
		WarnBudget:       warnsink.WriteBudget,
	}}
	for _, change := range adjust {
		change(&setup)
	}
	needs := setup.Needs
	if needs.Persists == nil {
		needs.Persists = inflight.NewWrites(needs.Grace)
	}
	needs.Sink = newSink(needs, setup.out)
	keeper := New(needs)
	t.Cleanup(needs.Sink.Close)
	t.Cleanup(keeper.StopLive)
	return keeper
}

func newSink(needs Needs, out io.Writer) *warnsink.Sink {
	messages := needs.Messages.For(i18n.English)
	lines := warnsink.Lines{
		Lost: func(lost int) string {
			return messages.Text(clitext.WarnWarningsDropped, clitext.Params{clitext.ParamCount: lost})
		},
		StillRunning: func() string { return messages.Text(clitext.WarnWriteStillRunning, nil) },
	}
	return warnsink.New(out, lines, needs.Log, needs.WarnBudget)
}

func within(grace time.Duration) func(*rigSetup) {
	return func(setup *rigSetup) { setup.Grace = grace }
}

func warnedWithin(budget time.Duration) func(*rigSetup) {
	return func(setup *rigSetup) { setup.WarnBudget = budget }
}

func warningTo(out io.Writer) func(*rigSetup) {
	return func(setup *rigSetup) { setup.out = out }
}

func (r *rig) openAlone(ctx context.Context, name string) error {
	sess, _ := r.records.Find(name)
	r.lifecycle.Lock()
	defer r.releaseLifecycle()
	return r.openLocked(ctx, sess)
}

func (r *rig) openBridged(ctx context.Context, name string) (retiredBatch, error) {
	sess, _ := r.records.Find(name)
	r.lifecycle.Lock()
	defer r.releaseLifecycle()
	batch := r.newBatch()
	retired, err := r.openBridgedLocked(ctx, sess, batch.window)
	r.journalStart(name, err)
	batch.retired = retired
	return batch, err
}

func (r *rig) openBridgedAndAwait(ctx context.Context, name string) error {
	batch, err := r.openBridged(ctx, name)
	batch.await(r.Keeper)
	return err
}

func (r *rig) openPersisting(ctx context.Context, name string, persist func() error) error {
	sess, _ := r.records.Find(name)
	batch, err := r.openThenPersist(ctx, sess, persist)
	batch.await(r.Keeper)
	return err
}

func persisted() error { return nil }

func awaitWarningsQuiet(t *testing.T, keeper *Keeper) {
	t.Helper()
	quiet := keeper.needs.Sink.Flush(func(done <-chan struct{}) bool {
		select {
		case <-done:
			return true
		case <-time.After(waitGuard):
			return false
		}
	})
	if !quiet {
		t.Fatal("the warning sink did not finish its last write")
	}
}

func isClosed(signal <-chan struct{}) bool {
	select {
	case <-signal:
		return true
	default:
		return false
	}
}

func closedSignal() <-chan struct{} {
	signal := make(chan struct{})
	close(signal)
	return signal
}

func mustPut(records *recordBook, names ...string) {
	for _, name := range names {
		records.put(Session{Name: name, Incarnation: "first-" + name})
	}
}

type calls struct {
	mu    sync.Mutex
	names []string
}

func (c *calls) add(name string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.names = append(c.names, name)
}

func (c *calls) all() []string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return slices.Clone(c.names)
}

func awaitDone(t *testing.T, done <-chan struct{}, failure string) {
	t.Helper()
	warntest.Await(t, done, failure)
}
