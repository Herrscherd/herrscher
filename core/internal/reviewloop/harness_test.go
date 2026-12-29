package reviewloop_test

import (
	"path/filepath"
	"slices"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
	"github.com/Herrscherd/herrscher/core/internal/reviewloop"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const session = "alpha"

type seedRecorder struct {
	accept bool
	tasks  []string
}

func (r *seedRecorder) seed(_, task string) bool {
	r.tasks = append(r.tasks, task)
	return r.accept
}

type racingStore struct {
	reviewloop.Sessions

	before func()
	raced  bool
}

func (r *racingStore) CompareAndSetReviewPosition(name string, prev, next reviewloop.Position) (bool, error) {
	if !r.raced {
		r.raced = true
		r.before()
	}
	return r.Sessions.CompareAndSetReviewPosition(name, prev, next)
}

type casStore struct {
	reviewloop.Sessions

	claimed bool
	err     error
}

func (s casStore) CompareAndSetReviewPosition(string, reviewloop.Position, reviewloop.Position) (bool, error) {
	return s.claimed, s.err
}

type unknownStore struct {
	reviewloop.Sessions
}

func (unknownStore) ReviewPositionOf(string) (reviewloop.Position, bool) {
	return reviewloop.Position{}, false
}

func loopOn(t *testing.T, sessions reviewloop.Sessions, seed func(string, string) bool) (*reviewloop.Loop, forge.PullRequestRef) {
	t.Helper()
	return reviewloop.New(reviewloop.Needs{
		Messages: clitext.NewMessages(),
		Language: func(string) i18n.Language { return i18n.English },
		Sessions: sessions,
		Seed:     seed,
		Trust:    reviewloop.NewTrust(nil),
		Now:      time.Now,
		Limit:    time.Minute,
	}), forgefake.PullRef(t)
}

func path(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "state.json")
}

func stateOnPullRequest(t *testing.T, file string) *state.State {
	t.Helper()
	st := state.NewState(file)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: session, PullRequest: forgefake.Number, PullRequestState: contracts.PullRequestOpen}, nil); err != nil {
		t.Fatal(err)
	}
	return st
}

func ownReply(body string) reviewloop.Pending {
	return reviewloop.Pending{Thread: "t1", Digest: reviewloop.Digest(body), Login: forgefake.Login}
}

func reply(t *testing.T, loop *reviewloop.Loop, fake *forgefake.Fake, ref forge.PullRequestRef, body string) {
	t.Helper()
	thread, err := forge.NewThreadRef(ref, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := loop.Expect(session, ref.Number(), ownReply(body)); err != nil {
		t.Fatal(err)
	}
	if err := fake.ReplyToThread(t.Context(), thread, body); err != nil {
		t.Fatal(err)
	}
	loop.Observe(t.Context(), session, fake, ref)
}

func rivalPending(t *testing.T, st *state.State) {
	t.Helper()
	prev, ok := st.ReviewPositionOf(session)
	if !ok {
		t.Fatalf("no session %q", session)
	}
	next := prev
	next.Pending = append(slices.Clone(prev.Pending), reviewloop.Pending{Thread: "t7", Digest: reviewloop.Digest("other"), PostedAt: time.Now()})
	if ok, err := st.CompareAndSetReviewPosition(session, prev, next); err != nil || !ok {
		t.Fatalf("rival claim = %v, %v, want accepted", ok, err)
	}
}

func hasPending(position reviewloop.Position, thread string) bool {
	return slices.ContainsFunc(position.Pending, func(entry reviewloop.Pending) bool { return entry.Thread == thread })
}
