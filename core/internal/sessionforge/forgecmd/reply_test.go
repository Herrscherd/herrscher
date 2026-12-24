package forgecmd_test

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"

	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/reviewloop"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type seedRecorder struct {
	accept bool
	tasks  []string
}

func (r *seedRecorder) seed(_, task string) bool {
	r.tasks = append(r.tasks, task)
	return r.accept
}

type unwritableReviews struct {
	*state.State

	err error
}

func (s unwritableReviews) CompareAndSetReviewPosition(string, reviewloop.Position, reviewloop.Position) (bool, error) {
	return false, s.err
}

func reviewTestLoop(t *testing.T, st reviewloop.Sessions, seed func(string, string) bool) (*reviewloop.Loop, contracts.PullRequestRef) {
	t.Helper()
	loop := reviewloop.New(reviewloop.Needs{
		Messages: clitext.NewMessages(),
		Language: func(string) i18n.Language { return i18n.English },
		Sessions: st,
		Seed:     seed,
		Trust:    reviewloop.NewTrust(nil),
		Now:      time.Now,
		Limit:    exchangeLimit,
	})
	return loop, forgefake.PullRef(t)
}

func replyTestState(t *testing.T) *state.State {
	t.Helper()
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	sessionforgetest.AddSession(t, st, "alpha", sessionforgetest.Clone(t), forgefake.Number)
	return st
}

func replyRegistry(t *testing.T, st *state.State, fake *forgefake.Fake, loop *reviewloop.Loop) *cli.Registry {
	t.Helper()
	needs := sessionforgetest.Needs(st, fake)
	needs.Reviews = loop
	return deskRegistry(t, needs)
}

func postReply(t *testing.T, reg *cli.Registry, body string) {
	t.Helper()
	if _, err := runPR(t, reg, "reply", "--name", "alpha", "--thread", "t1", "--body", body); err != nil {
		t.Fatal(err)
	}
}

func TestReplyToAThreadDeliversTheCommentsItLeftOutOfThePosition(t *testing.T) {
	st := replyTestState(t)
	recorder := &seedRecorder{accept: true}
	loop, ref := reviewTestLoop(t, st, recorder.seed)
	fake := &forgefake.Fake{ThreadPages: [][]contracts.ReviewThread{{forgefake.OwnerThread()}}}
	loop.Observe(t.Context(), "alpha", fake, ref)

	fake.ThreadPages = [][]contracts.ReviewThread{{forgefake.Thread(
		forgefake.CommentAt(forgefake.Owner(), "rename this", time.Time{}),
		forgefake.CommentAt(forgefake.Member("bob"), "also check the error", time.Now()),
	)}}
	postReply(t, replyRegistry(t, st, fake, loop), "done")

	if len(fake.Replies) != 1 {
		t.Fatalf("replies posted = %d, want 1", len(fake.Replies))
	}
	if len(recorder.tasks) != 2 || !strings.Contains(recorder.tasks[1], "also check the error") {
		t.Fatalf("after the reply, messages = %q, want the new member comment delivered without a change of the pull request", recorder.tasks)
	}
}

func TestReplyOfAMemberIsNotHandedBackButALaterHumanReplyIs(t *testing.T) {
	st := replyTestState(t)
	recorder := &seedRecorder{accept: true}
	loop, ref := reviewTestLoop(t, st, recorder.seed)
	fake := &forgefake.Fake{ThreadPages: [][]contracts.ReviewThread{{forgefake.OwnerThread()}}}
	loop.Observe(t.Context(), "alpha", fake, ref)

	postReply(t, replyRegistry(t, st, fake, loop), "done")
	if len(recorder.tasks) != 1 {
		t.Fatalf("after the member reply, messages = %d, want 1: the agent's own reply came back", len(recorder.tasks))
	}
	if sess, ok := st.FindSession("alpha"); !ok || len(sess.ReviewOwn) != 1 {
		t.Fatalf("own replies kept = %v, want the reply recorded on the session", sess.ReviewOwn)
	}

	fake.ThreadPages[0][0].Comments = append(fake.ThreadPages[0][0].Comments, forgefake.CommentAt(forgefake.Member("bob"), "also check the error", time.Now()))
	loop.Observe(t.Context(), "alpha", fake, ref)

	if len(recorder.tasks) != 2 || !strings.Contains(recorder.tasks[1], "also check the error") {
		t.Fatalf("after a later human reply, messages = %q, want it delivered", recorder.tasks)
	}
	if strings.Contains(recorder.tasks[1], "author: herrscher") {
		t.Fatalf("the agent's own reply came back in %q", recorder.tasks[1])
	}
}

func TestReplyRefusedWhenItCannotBeTracked(t *testing.T) {
	cases := []struct {
		name  string
		fake  *forgefake.Fake
		store func(st *state.State) reviewloop.Sessions
	}{
		{name: "connection read fails", fake: &forgefake.Fake{ConnErr: errors.New("forge offline")}, store: func(st *state.State) reviewloop.Sessions { return st }},
		{name: "login unknown", fake: &forgefake.Fake{NoLogin: true}, store: func(st *state.State) reviewloop.Sessions { return st }},
		{name: "state write fails", fake: &forgefake.Fake{}, store: func(st *state.State) reviewloop.Sessions {
			return unwritableReviews{State: st, err: errors.New("disk full")}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := replyTestState(t)
			loop, _ := reviewTestLoop(t, tc.store(st), (&seedRecorder{accept: true}).seed)

			_, err := runPR(t, replyRegistry(t, st, tc.fake, loop), "reply", "--name", "alpha", "--thread", "t1", "--body", "done")

			if err == nil {
				t.Fatal("reply accepted, want it refused before publication")
			}
			if len(tc.fake.Replies) != 0 {
				t.Fatalf("replies = %q, want none published", tc.fake.Replies)
			}
		})
	}
}

func TestReplyForgetsItsPendingEntryOnlyOnAClearRefusal(t *testing.T) {
	cases := []struct {
		name        string
		replyErr    error
		wantPending int
	}{
		{name: "forge refuses the reply", replyErr: contracts.ErrForgeForbidden, wantPending: 0},
		{name: "rate limited", replyErr: &contracts.ForgeRateLimitedError{}, wantPending: 0},
		{name: "reply timed out", replyErr: context.DeadlineExceeded, wantPending: 1},
		{name: "network failure", replyErr: errors.New("connection reset"), wantPending: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := replyTestState(t)
			loop, _ := reviewTestLoop(t, st, (&seedRecorder{accept: true}).seed)
			fake := &forgefake.Fake{ReplyErr: tc.replyErr}

			_, err := runPR(t, replyRegistry(t, st, fake, loop), "reply", "--name", "alpha", "--thread", "t1", "--body", "done")

			if err == nil {
				t.Fatal("reply accepted, want the forge failure reported")
			}
			if sess, _ := st.FindSession("alpha"); len(sess.ReviewPending) != tc.wantPending {
				t.Fatalf("pending = %v, want %d entries", sess.ReviewPending, tc.wantPending)
			}
		})
	}
}
