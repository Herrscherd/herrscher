package state

import (
	"errors"
	"path/filepath"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func reviewSetup(t *testing.T) (*State, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	must(t, s.AddSessionInSlot(Session{Name: "main"}, nil))
	must(t, s.AddSessionInSlot(Session{Name: "rev"}, nil))
	must(t, s.RecordPullRequest("main", PullRequestRecord{Number: 7, State: contracts.PullRequestOpen, HeadSHA: "aaa"}))
	return s, path
}

func runningReview(s *State) *AgentReview {
	return &AgentReview{Session: "rev", Incarnation: s.SessionIncarnation("rev"), Agent: "claude", Commit: "aaa", State: AgentReviewRunning, At: time.Unix(1, 0)}
}

func TestAgentReviewStateRefusesAnyWordOutsideTheFour(t *testing.T) {
	var state AgentReviewState
	if err := state.UnmarshalText([]byte("stuck")); !errors.Is(err, ErrAgentReviewState) {
		t.Fatalf("UnmarshalText(stuck) = %v, want ErrAgentReviewState", err)
	}
	if _, err := AgentReviewState(0).MarshalText(); !errors.Is(err, ErrAgentReviewState) {
		t.Fatalf("MarshalText(zero state) = %v, want ErrAgentReviewState", err)
	}
	for _, word := range []string{"running", "approved", "changes", "failed"} {
		var parsed AgentReviewState
		must(t, parsed.UnmarshalText([]byte(word)))
		back, err := parsed.MarshalText()
		must(t, err)
		if string(back) != word {
			t.Fatalf("state %q round-trips to %q", word, back)
		}
	}
}

func TestSettleAgentReviewFailsARunningReviewWhoseReviewerIsGone(t *testing.T) {
	s, _ := reviewSetup(t)
	review := runningReview(s)
	must(t, s.SetAgentReview("main", review))

	if got := s.SettleAgentReview(review); got.State != AgentReviewRunning {
		t.Fatalf("settled state with a live reviewer = %v, want running", got.State)
	}
	must(t, s.RemoveSession("rev"))
	if got := s.SettleAgentReview(review); got.State != AgentReviewFailed {
		t.Fatalf("settled state after the reviewer is removed = %v, want failed", got.State)
	}
	if review.State != AgentReviewRunning {
		t.Fatal("SettleAgentReview changed the stored review, it must only return the settled copy")
	}
}

func TestSettleAgentReviewFailsWhenTheReviewerWasReplacedWithTheSameName(t *testing.T) {
	s, _ := reviewSetup(t)
	review := runningReview(s)
	must(t, s.RemoveSession("rev"))
	must(t, s.AddSessionInSlot(Session{Name: "rev"}, nil))

	if got := s.SettleAgentReview(review); got.State != AgentReviewFailed {
		t.Fatalf("settled state after a same-name reviewer replaced it = %v, want failed", got.State)
	}
}

func TestSettleAgentReviewKeepsAFinishedReviewWhoseReviewerIsGone(t *testing.T) {
	s, _ := reviewSetup(t)
	approved := runningReview(s)
	approved.State = AgentReviewApproved
	must(t, s.RemoveSession("rev"))

	if got := s.SettleAgentReview(approved); got.State != AgentReviewApproved {
		t.Fatalf("settled state of an approved review = %v, want approved", got.State)
	}
	if got := s.SettleAgentReview(nil); got != nil {
		t.Fatalf("settled nil review = %v, want nil", got)
	}
}

func TestFinishAgentReviewAcceptsOneVerdictFromTheReviewerOnTheReviewedCommit(t *testing.T) {
	s, _ := reviewSetup(t)
	must(t, s.SetAgentReview("main", runningReview(s)))
	at := time.Unix(9, 0)

	if ok, err := s.FinishAgentReview("main", "other", "aaa", AgentReviewApproved, "fine", at); ok || err != nil {
		t.Fatalf("verdict from another session = %v, %v, want refused", ok, err)
	}
	if ok, err := s.FinishAgentReview("main", "rev", "bbb", AgentReviewApproved, "fine", at); ok || err != nil {
		t.Fatalf("verdict on another commit = %v, %v, want refused", ok, err)
	}
	if ok, err := s.FinishAgentReview("main", "rev", "aaa", AgentReviewRunning, "fine", at); ok || !errors.Is(err, ErrAgentReviewState) {
		t.Fatalf("verdict running = %v, %v, want ErrAgentReviewState", ok, err)
	}
	ok, err := s.FinishAgentReview("main", "rev", "aaa", AgentReviewChanges, "fix the bug", at)
	must(t, err)
	if !ok {
		t.Fatal("verdict from the reviewer on the reviewed commit refused")
	}
	if ok, err := s.FinishAgentReview("main", "rev", "aaa", AgentReviewApproved, "again", at); ok || err != nil {
		t.Fatalf("second verdict = %v, %v, want refused", ok, err)
	}
	final, _ := s.FindSession("main")
	if final.AgentReview.State != AgentReviewChanges || final.AgentReview.Summary != "fix the bug" {
		t.Fatalf("stored review = %+v, want changes with its summary", final.AgentReview)
	}
}

func TestRecordPullRequestKeepsTheAgentReviewAcrossAReload(t *testing.T) {
	s, path := reviewSetup(t)
	must(t, s.SetAgentReview("main", runningReview(s)))
	must(t, s.RefreshPullRequest("main", PullRequestRecord{Number: 7, State: contracts.PullRequestOpen, HeadSHA: "bbb"}))

	reloaded, err := LoadState(path)
	must(t, err)
	sess, _ := reloaded.FindSession("main")
	if sess.AgentReview == nil || sess.AgentReview.Commit != "aaa" || sess.AgentReview.State != AgentReviewRunning {
		t.Fatalf("review after a forge refresh and a reload = %+v, want the running review on aaa", sess.AgentReview)
	}
	if got := sess.PullRequestRecord().Review; got == nil || got.Commit != "aaa" {
		t.Fatalf("record review = %+v, want the stored review", got)
	}
}
