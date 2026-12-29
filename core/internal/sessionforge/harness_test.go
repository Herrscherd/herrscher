package sessionforge_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"log/slog"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/internal/ciloop"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
	"github.com/Herrscherd/herrscher/core/internal/reviewloop"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type announcement struct {
	session string
	notice  contracts.Notice
}

type announcer struct {
	mu     sync.Mutex
	opened bool
	heard  []announcement
}

func (a *announcer) Ready() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.opened
}

func (a *announcer) Announce(session string, notice contracts.Notice) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.heard = append(a.heard, announcement{session: session, notice: notice})
}

func (a *announcer) open() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.opened = true
}

func (a *announcer) announcements() []announcement {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.heard
}

func requireNothingAnnounced(t *testing.T, a *announcer, when string) {
	t.Helper()
	if heard := a.announcements(); len(heard) != 0 {
		t.Fatalf("announced %+v %s, want nothing", heard, when)
	}
}

func requireOneEndAnnounced(t *testing.T, a *announcer, code contracts.Code) contracts.Notice {
	t.Helper()
	heard := a.announcements()
	if len(heard) != 1 || heard[0].session != sessionforgetest.Session || heard[0].notice.Code != code {
		t.Fatalf("announced %+v, want notice code %d once for session %q", heard, code, sessionforgetest.Session)
	}
	return heard[0].notice
}

func watcherOf(needs sessionforge.Needs, st *state.State) (*sessionforge.Watcher, *sessionforge.Desk) {
	return seedingWatcher(needs, st, func(string, string) bool { return false })
}

func seedingWatcher(needs sessionforge.Needs, st *state.State, seed func(session, task string) bool) (*sessionforge.Watcher, *sessionforge.Desk) {
	needs.Reviews = reviewloop.New(reviewloop.Needs{
		Messages: needs.Messages,
		Language: needs.Language,
		Sessions: st,
		Seed:     seed,
		Trust:    reviewloop.NewTrust(nil),
		Now:      needs.Clock.Now,
		Limit:    needs.Limit,
	})
	desk := sessionforge.NewDesk(needs)
	watcher := sessionforge.NewWatcher(desk, ciloop.New(ciloop.Needs{
		Messages: needs.Messages,
		Language: needs.Language,
		Sessions: st,
		Seed:     seed,
		Notify:   func(string, contracts.Notice) bool { return true },
		Red:      func(string, forge.PullRequest, ciloop.Red) {},
		Entropy:  rand.Reader,
		Limit:    needs.Limit,
	}))
	watcher.StartWithoutDelay()
	return watcher, desk
}

func newWatcher(t *testing.T, st *state.State, client forge.Forge, clock *sessionforgetest.Clock) (*sessionforge.Watcher, *sessionforge.Desk) {
	t.Helper()
	sessionforgetest.RegisterForgeHost(t)
	needs := sessionforgetest.Needs(st, client)
	needs.Clock = clock
	watcher, desk := watcherOf(needs, st)
	t.Cleanup(watcher.Wait)
	return watcher, desk
}

func watchContext(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	return ctx
}

func waitUntil(t *testing.T, what string, holds func() bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), watchTestTimeout)
	defer cancel()
	poll := time.NewTicker(time.Millisecond)
	defer poll.Stop()
	for !holds() {
		select {
		case <-poll.C:
		case <-ctx.Done():
			t.Fatalf("timed out waiting for %s", what)
		}
	}
}

func waitUntilFollowed(t *testing.T, watcher *sessionforge.Watcher) sessionforge.Following {
	t.Helper()
	waitUntil(t, "beta to be followed", func() bool {
		_, ok := watcher.Following("beta")
		return ok
	})
	following, _ := watcher.Following("beta")
	return following
}

type logBuffer struct {
	mu      sync.Mutex
	written bytes.Buffer
}

func (b *logBuffer) Write(line []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.written.Write(line)
}

func (b *logBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.written.String()
}

func captureLogs(t *testing.T) *logBuffer {
	t.Helper()
	logs := &logBuffer{}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(logs, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return logs
}

func openPull() forgefake.Fake {
	return forgefake.Fake{Pull: forge.PullRequest{State: contracts.PullRequestOpen, Revision: "r1"}}
}
