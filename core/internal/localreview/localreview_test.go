package localreview_test

import (
	"context"
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/localreview"
	"github.com/Herrscherd/herrscher/core/internal/reviewview"
)

type shelf struct {
	alpha localreview.Session
}

func (s *shelf) Reviewed(session string) (localreview.Session, bool) {
	return s.alpha, session == s.alpha.Name
}

func (s *shelf) ChangeNotes(_ string, change func(localreview.Notes) (localreview.Notes, error)) error {
	notes, err := change(s.alpha.Notes)
	if err != nil {
		return err
	}
	s.alpha.Notes = notes
	return nil
}

func (s *shelf) RecordPreReview(_ string, review localreview.PreReview) error {
	s.alpha.PreReview = &review
	return nil
}

type worktree struct {
	commit string
	fault  error
}

func (w *worktree) head(context.Context, string) (string, error) { return w.commit, w.fault }

func deskOver(sessions *shelf, checkout *worktree) *localreview.Desk {
	return localreview.NewDesk(localreview.Needs{Sessions: sessions, Head: checkout.head, Clock: noon})
}

func alpha() *shelf {
	return &shelf{alpha: localreview.Session{Name: "alpha", Agent: "worker"}}
}

func as(t *testing.T, principal authz.Principal) context.Context {
	t.Helper()
	return authz.WithPrincipal(t.Context(), principal)
}

func remark() localreview.Remark {
	return localreview.Remark{Path: "frame.go", Line: 2, Body: "check this"}
}

func TestACommentIsSignedByWhoWritesIt(t *testing.T) {
	cases := map[string]struct {
		caller  authz.Principal
		agent   string
		author  string
		byAgent bool
	}{
		"a person":                       {authz.Principal{ID: "bob"}, "worker", "bob", false},
		"the operator of the machine":    {authz.Principal{}, "worker", authz.LocalPersonID, false},
		"the agent of the session":       {authz.SessionPrincipal("alpha"), "worker", "worker", true},
		"a session without an own agent": {authz.SessionPrincipal("alpha"), "", "alpha", true},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			sessions := alpha()
			sessions.alpha.Agent = tc.agent
			written, err := deskOver(sessions, &worktree{}).Comment(as(t, tc.caller), "alpha", remark())
			if err != nil {
				t.Fatal(err)
			}
			kept := sessions.alpha.Notes.Comments
			if len(kept) != 1 || kept[0].ID != written || kept[0].Author != tc.author || kept[0].ByAgent != tc.byAgent {
				t.Errorf("comments = %+v, want %q written by %q", kept, written, tc.author)
			}
		})
	}
}

func TestTheAgentOfAnotherSessionWritesNothing(t *testing.T) {
	sessions := alpha()
	desk := deskOver(sessions, &worktree{})
	written, err := desk.Comment(as(t, authz.Principal{ID: "bob"}), "alpha", remark())
	if err != nil {
		t.Fatal(err)
	}
	other := as(t, authz.SessionPrincipal("beta"))
	_, commented := desk.Comment(other, "alpha", remark())
	attempts := map[string]error{
		"comment": commented,
		"reply":   desk.Reply(other, "alpha", written, "answer"),
		"resolve": desk.Resolve(other, "alpha", written),
	}
	for what, refusal := range attempts {
		if !errors.Is(refusal, localreview.ErrOtherAgent) {
			t.Errorf("%s: got %v, want ErrOtherAgent", what, refusal)
		}
	}
	if kept := sessions.alpha.Notes.Comments; len(kept) != 1 || kept[0].Resolved || len(kept[0].Replies) != 0 {
		t.Errorf("comments = %+v, want the person's one untouched", kept)
	}
}

func TestAnUnknownSessionIsNamed(t *testing.T) {
	desk := deskOver(alpha(), &worktree{})
	_, listed := desk.Comments("ghost")
	_, commented := desk.Comment(t.Context(), "ghost", remark())
	attempts := map[string]error{
		"list":       listed,
		"comment":    commented,
		"pre-review": desk.PreReview(t.Context(), "ghost", "bugs=0"),
	}
	for what, refusal := range attempts {
		if unknown, named := errors.AsType[*localreview.UnknownSessionError](refusal); !named || unknown.Session != "ghost" {
			t.Errorf("%s: got %v, want ghost named", what, refusal)
		}
	}
	if view := desk.View(t.Context(), "ghost"); view.Notes != nil || view.Threads != nil || view.PreReview != nil {
		t.Errorf("View = %+v, want nothing", view)
	}
}

func TestTheViewSeparatesTheAgentsNotesFromThePersonsThreads(t *testing.T) {
	desk := deskOver(alpha(), &worktree{})
	agentCaller, bob := as(t, authz.SessionPrincipal("alpha")), as(t, authz.Principal{ID: "bob"})
	if _, err := desk.Comment(agentCaller, "alpha", localreview.Remark{Path: "frame.go", Line: 1, Body: "agent note"}); err != nil {
		t.Fatal(err)
	}
	thread, err := desk.Comment(bob, "alpha", localreview.Remark{Path: "frame.go", Line: 2, Body: "person thread"})
	if err != nil {
		t.Fatal(err)
	}
	if err := desk.Reply(agentCaller, "alpha", thread, "answer"); err != nil {
		t.Fatal(err)
	}

	view := desk.View(bob, "alpha")
	if len(view.Notes) != 1 || view.Notes[0].Agent != "worker" || view.Notes[0].Body != "agent note" {
		t.Errorf("notes = %+v, want the agent's one", view.Notes)
	}
	if len(view.Threads) != 1 || len(view.Threads[0].Comments) != 2 {
		t.Fatalf("threads = %+v, want the person's one with its answer", view.Threads)
	}
	opened, answered := view.Threads[0].Comments[0], view.Threads[0].Comments[1]
	if opened.Body != "person thread" || !opened.Reviewer || !*opened.Mine {
		t.Errorf("opening message = %+v, want the caller's own", opened)
	}
	if answered.Body != "answer" || answered.Reviewer || *answered.Mine {
		t.Errorf("answer = %+v, want the agent's", answered)
	}
	if seen := desk.View(as(t, authz.Principal{ID: "carol"}), "alpha").Threads[0].Comments[0]; *seen.Mine {
		t.Error("carol sees bob's thread as her own")
	}
}

func TestAResolvedCommentLeavesTheView(t *testing.T) {
	desk := deskOver(alpha(), &worktree{})
	for _, caller := range []authz.Principal{authz.SessionPrincipal("alpha"), {ID: "bob"}} {
		written, err := desk.Comment(as(t, caller), "alpha", remark())
		if err != nil {
			t.Fatal(err)
		}
		if err := desk.Resolve(as(t, authz.Principal{ID: "bob"}), "alpha", written); err != nil {
			t.Fatal(err)
		}
	}
	if view := desk.View(t.Context(), "alpha"); len(view.Notes) != 0 || len(view.Threads) != 0 {
		t.Errorf("View = %+v, want no open comment", view)
	}
	if kept, err := desk.Comments("alpha"); err != nil || len(kept) != 2 {
		t.Errorf("Comments = %+v, %v, want both kept", kept, err)
	}
}

func TestThePreReviewShowsOnlyWhileItsCommitIsTheOneOfTheWorktree(t *testing.T) {
	checkout := &worktree{commit: "abc"}
	desk := deskOver(alpha(), checkout)
	if err := desk.PreReview(t.Context(), "alpha", "bugs=0,quality=1"); err != nil {
		t.Fatal(err)
	}
	shown := desk.View(t.Context(), "alpha").PreReview
	want := []reviewview.Axis{{Axis: forge.AxisQuality.String(), Blocking: 1}, {Axis: forge.AxisBugs.String()}}
	if shown == nil || len(shown.Axes) != len(want) || shown.Axes[0] != want[0] || shown.Axes[1] != want[1] {
		t.Fatalf("pre-review = %+v, want %+v", shown, want)
	}

	checkout.commit = "def"
	if moved := desk.View(t.Context(), "alpha").PreReview; moved != nil {
		t.Errorf("pre-review = %+v after the worktree moved, want none", moved)
	}
	checkout.commit, checkout.fault = "abc", localreview.ErrUnreadable
	if unread := desk.View(t.Context(), "alpha").PreReview; unread != nil {
		t.Errorf("pre-review = %+v of an unreadable worktree, want none", unread)
	}
}

func TestTheLastCheckShowsWithoutARecordedReview(t *testing.T) {
	sessions := alpha()
	sessions.alpha.Check = &localreview.Check{Command: "make check", State: "running"}
	shown := deskOver(sessions, &worktree{}).View(t.Context(), "alpha").PreReview
	if shown == nil || shown.Check == nil || shown.Check.Command != "make check" || shown.Check.State != "running" || len(shown.Axes) != 0 {
		t.Fatalf("pre-review = %+v, want the running check alone", shown)
	}
}

func TestAPreReviewIsRefusedBeforeAnythingIsRecorded(t *testing.T) {
	cases := map[string]struct {
		axes string
		head error
		want error
	}{
		"another machine": {"bugs=0", localreview.ErrRemote, localreview.ErrRemote},
		"no worktree":     {"bugs=0", localreview.ErrNoWorktree, localreview.ErrNoWorktree},
		"unknown axis":    {"nonsense", nil, nil},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			sessions := alpha()
			err := deskOver(sessions, &worktree{commit: "abc", fault: tc.head}).PreReview(t.Context(), "alpha", tc.axes)
			if tc.want == nil {
				if malformed, found := errors.AsType[*localreview.AxesError](err); !found || malformed.Text != tc.axes || malformed.Cause == nil {
					t.Fatalf("got %v, want the axes refused", err)
				}
			} else if !errors.Is(err, tc.want) {
				t.Fatalf("got %v, want %v", err, tc.want)
			}
			if sessions.alpha.PreReview != nil {
				t.Errorf("the refused review was recorded: %+v", sessions.alpha.PreReview)
			}
		})
	}
}
