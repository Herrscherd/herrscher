package host

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/prwatch"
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

func watchedState(t *testing.T) *state.State {
	t.Helper()
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	openPRSession(t, st, "main", "")
	return st
}

func reviewTestLoop(t *testing.T, st reviewStore, seed func(string, string) bool) (*reviewloop.Loop, contracts.PullRequestRef) {
	t.Helper()
	return newReviewLoop(clitext.NewMessages(), fixedLanguage(i18n.English), st, seed), forgefake.PullRef(t)
}

func replyTestState(t *testing.T) *state.State {
	t.Helper()
	registerTestForgeHost(t)
	t.Helper()
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	openPRSession(t, st, "alpha", prFixtureRepo(t))
	return st
}

func replyRegistry(t *testing.T, st *state.State, fake *forgefake.Fake, loop *reviewloop.Loop) *cli.Registry {
	t.Helper()
	registerTestForgeHost(t)
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := addSessionPRVerbs(reg, clitext.NewMessages(), fixedLanguage(i18n.English), st, coveringGate(t, prFixtureRepository), prForgeOpener(fake), nil, loop, nil); err != nil {
		t.Fatal(err)
	}
	return reg
}

func postReply(t *testing.T, reg *cli.Registry, body string) {
	t.Helper()
	if _, err := runPR(t, reg, verbPRReply, "--name", "alpha", "--thread", "t1", "--body", body); err != nil {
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

func TestReviewAuthorsSettingReachesTheTrust(t *testing.T) {
	t.Setenv(envReviewAuthors, "carol, Dan")
	trust := reviewTrust()
	listed := contracts.ReviewComment{Author: contracts.ForgeActor{Login: "carol", Association: contracts.AssociationCollaborator}, Body: "x"}
	unlisted := contracts.ReviewComment{Author: contracts.ForgeActor{Login: "eve", Association: contracts.AssociationCollaborator}, Body: "x"}
	if !trust.Trusts(listed) {
		t.Fatal("a collaborator named in HERRSCHER_REVIEW_AUTHORS is refused")
	}
	if trust.Trusts(unlisted) {
		t.Fatal("a collaborator not named in HERRSCHER_REVIEW_AUTHORS is accepted")
	}
}

func TestReviewAuthorsReachTheAgentOnlyWhenListed(t *testing.T) {
	cases := []struct {
		name   string
		listed string
		want   int
	}{
		{name: "listed collaborator", listed: "carol", want: 1},
		{name: "unlisted collaborator", listed: "dan", want: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(envReviewAuthors, tc.listed)
			st := watchedState(t)
			recorder := &seedRecorder{accept: true}
			loop, ref := reviewTestLoop(t, st, recorder.seed)
			client := &forgefake.Fake{ThreadPages: [][]contracts.ReviewThread{{collaboratorThread("carol")}}}

			loop.Observe(t.Context(), "main", client, ref)

			if len(recorder.tasks) != tc.want {
				t.Fatalf("messages = %d, want %d", len(recorder.tasks), tc.want)
			}
		})
	}
}

func collaboratorThread(login string) contracts.ReviewThread {
	return contracts.ReviewThread{ID: "t2", Path: "main.go", Line: 9, Comments: []contracts.ReviewComment{{
		Author: contracts.ForgeActor{Login: login, Association: contracts.AssociationCollaborator},
		Body:   "please rename",
	}}}
}

func TestReplyRefusedWhenItCannotBeTracked(t *testing.T) {
	cases := []struct {
		name  string
		fake  *forgefake.Fake
		store func(st *state.State) reviewStore
	}{
		{name: "connection read fails", fake: &forgefake.Fake{ConnErr: errors.New("forge offline")}, store: func(st *state.State) reviewStore { return st }},
		{name: "login unknown", fake: &forgefake.Fake{NoLogin: true}, store: func(st *state.State) reviewStore { return st }},
		{name: "state write fails", fake: &forgefake.Fake{}, store: func(st *state.State) reviewStore { return unwritableReviews{State: st, err: errors.New("disk full")} }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			st := replyTestState(t)
			loop, _ := reviewTestLoop(t, tc.store(st), (&seedRecorder{accept: true}).seed)

			_, err := runPR(t, replyRegistry(t, st, tc.fake, loop), verbPRReply, "--name", "alpha", "--thread", "t1", "--body", "done")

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

			_, err := runPR(t, replyRegistry(t, st, fake, loop), verbPRReply, "--name", "alpha", "--thread", "t1", "--body", "done")

			if err == nil {
				t.Fatal("reply accepted, want the forge failure reported")
			}
			if sess, _ := st.FindSession("alpha"); len(sess.ReviewPending) != tc.wantPending {
				t.Fatalf("pending = %v, want %d entries", sess.ReviewPending, tc.wantPending)
			}
		})
	}
}

func TestRefusedByForgeClassifiesEachClearRefusal(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{name: "unauthorized", err: contracts.ErrForgeUnauthorized, want: true},
		{name: "forbidden", err: contracts.ErrForgeForbidden, want: true},
		{name: "not found", err: contracts.ErrForgeNotFound, want: true},
		{name: "wrong host", err: contracts.ErrForgeWrongHost, want: true},
		{name: "not connected", err: contracts.ErrForgeNotConnected, want: true},
		{name: "rate limited", err: &contracts.ForgeRateLimitedError{}, want: true},
		{name: "empty comment", err: contracts.ErrEmptyComment, want: true},
		{name: "invalid ref", err: contracts.ErrInvalidRef, want: true},
		{name: "invalid login", err: contracts.ErrInvalidForgeLogin, want: true},
		{name: "timeout", err: context.DeadlineExceeded, want: false},
		{name: "connection reset", err: errors.New("read tcp: connection reset by peer"), want: false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wrapped := fmt.Errorf("reply: %w", tc.err)
			if got := refusedByForge(wrapped); got != tc.want {
				t.Fatalf("refusedByForge = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestTheWatcherAndTheReplyCommandShareOneReviewLoop(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	lang := fixedLanguage(i18n.English)
	table := newSessionTable(clitext.NewMessages(), lang, st)
	watcher := newSessionPRWatcher(clitext.NewMessages(), lang, st, coveringGate(t, prFixtureRepository), prForgeOpener(&forgefake.Fake{}), nil, table.reviewLoopFor(), func(string, string) bool { return false }, nil, newPRSightings(prwatch.SystemClock()))
	if watcher.reviews != table.reviewLoopFor() {
		t.Fatal("the watcher and the reply command do not share one review loop")
	}
}
