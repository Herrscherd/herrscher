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
	return &AgentReview{PullRequest: 7, Session: "rev", Incarnation: s.SessionIncarnation("rev"), Agent: "relecteur", Commit: "aaa", State: AgentReviewRunning, At: time.Unix(1, 0)}
}

func liveOnly(names ...string) func(string) bool {
	return func(name string) bool {
		for _, live := range names {
			if live == name {
				return true
			}
		}
		return false
	}
}

func TestSettleAgentReviewFailsARunningReviewWhoseReviewerWasKilled(t *testing.T) {
	s, _ := reviewSetup(t)
	review := runningReview(s)
	must(t, s.SetAgentReview("main", review))
	s.SetSessionLiveness(liveOnly("main"))

	if got := s.SettleAgentReview(review); got.State != AgentReviewFailed {
		t.Fatalf("settled state of a killed reviewer still listed = %v, want failed", got.State)
	}
}

func TestSettleAgentReviewKeepsARunningReviewWhoseReviewerIsAtRest(t *testing.T) {
	s, _ := reviewSetup(t)
	review := runningReview(s)
	must(t, s.SetAgentReview("main", review))
	s.SetSessionLiveness(liveOnly("rev", "main"))

	if got := s.SettleAgentReview(review); got.State != AgentReviewRunning {
		t.Fatalf("settled state of a reviewer at rest = %v, want running", got.State)
	}
}

func TestSettleAgentReviewKeepsTheRunningReviewAcrossARestartOnceTheReviewerIsBack(t *testing.T) {
	s, path := reviewSetup(t)
	must(t, s.SetAgentReview("main", runningReview(s)))

	reloaded, err := LoadState(path)
	must(t, err)
	stored, _ := reloaded.FindSession("main")
	reloaded.SetSessionLiveness(liveOnly())
	if got := reloaded.SettleAgentReview(stored.AgentReview); got.State != AgentReviewFailed {
		t.Fatalf("settled state before the reviewer is back = %v, want failed", got.State)
	}
	reloaded.SetSessionLiveness(liveOnly("rev"))
	if got := reloaded.SettleAgentReview(stored.AgentReview); got.State != AgentReviewRunning {
		t.Fatalf("settled state after the reviewer is back = %v, want running", got.State)
	}
	again, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	kept, _ := again.FindSession("main")
	if kept.AgentReview.State != AgentReviewRunning {
		t.Fatalf("stored state = %v, want the running review kept", kept.AgentReview.State)
	}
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
	mustRemoveSession(t, s, "rev")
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
	mustRemoveSession(t, s, "rev")
	must(t, s.AddSessionInSlot(Session{Name: "rev"}, nil))

	if got := s.SettleAgentReview(review); got.State != AgentReviewFailed {
		t.Fatalf("settled state after a same-name reviewer replaced it = %v, want failed", got.State)
	}
}

func TestSettleAgentReviewKeepsAFinishedReviewWhoseReviewerIsGone(t *testing.T) {
	s, _ := reviewSetup(t)
	approved := runningReview(s)
	approved.State = AgentReviewApproved
	mustRemoveSession(t, s, "rev")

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
	incarnation := s.SessionIncarnation("rev")

	if ok, err := s.FinishAgentReview("main", "other", incarnation, "aaa", AgentReviewApproved, "fine", at); ok || err != nil {
		t.Fatalf("verdict from another session = %v, %v, want refused", ok, err)
	}
	if ok, err := s.FinishAgentReview("main", "rev", incarnation, "bbb", AgentReviewApproved, "fine", at); ok || err != nil {
		t.Fatalf("verdict on another commit = %v, %v, want refused", ok, err)
	}
	if ok, err := s.FinishAgentReview("main", "rev", incarnation, "aaa", AgentReviewRunning, "fine", at); ok || !errors.Is(err, ErrAgentReviewState) {
		t.Fatalf("verdict running = %v, %v, want ErrAgentReviewState", ok, err)
	}
	ok, err := s.FinishAgentReview("main", "rev", incarnation, "aaa", AgentReviewChanges, "fix the bug", at)
	must(t, err)
	if !ok {
		t.Fatal("verdict from the reviewer on the reviewed commit refused")
	}
	if ok, err := s.FinishAgentReview("main", "rev", incarnation, "aaa", AgentReviewApproved, "again", at); ok || err != nil {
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

func TestRecordPullRequestDropsAStoredAgentReviewOfAnotherPullRequest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	stale := &AgentReview{PullRequest: 7, Session: "rev", Commit: "aaa", State: AgentReviewRunning}
	must(t, s.AddSessionInSlot(Session{Name: "main", AgentReview: stale}, nil))
	must(t, s.RecordPullRequest("main", PullRequestRecord{Number: 8, State: contracts.PullRequestOpen, HeadSHA: "ccc"}))

	sess, _ := s.FindSession("main")
	if sess.AgentReview != nil {
		t.Fatalf("stored review after recording another pull request = %+v, want none", sess.AgentReview)
	}
}

func TestFinishAgentReviewRefusesAReviewerOfAnotherIncarnation(t *testing.T) {
	s, _ := reviewSetup(t)
	must(t, s.SetAgentReview("main", runningReview(s)))
	if ok, err := s.FinishAgentReview("main", "rev", s.SessionIncarnation("rev")+"-replaced", "aaa", AgentReviewApproved, "fine", time.Unix(9, 0)); ok || err != nil {
		t.Fatalf("verdict from another incarnation of the reviewer = %v, %v, want refused", ok, err)
	}
}

func TestSettleAgentReviewFailsWhenTheReviewerWasArchived(t *testing.T) {
	s, _ := reviewSetup(t)
	review := runningReview(s)
	must(t, s.SetAgentReview("main", review))
	must(t, s.SetArchived("rev", true))

	if got := s.SettleAgentReview(review); got.State != AgentReviewFailed {
		t.Fatalf("settled state after the reviewer was archived = %v, want failed", got.State)
	}
}

func TestFailAgentReviewByFailsTheRunningReviewOfAReviewerWhoEndedItsTurnWithoutAVerdict(t *testing.T) {
	s, _ := reviewSetup(t)
	must(t, s.SetAgentReview("main", runningReview(s)))

	if ok, err := s.FailAgentReviewBy("main", s.SessionIncarnation("main")); ok || err != nil {
		t.Fatalf("turn end of the session that asked for the review = %v, %v, want nothing changed", ok, err)
	}
	if ok, err := s.FailAgentReviewBy("rev", s.SessionIncarnation("rev")); !ok || err != nil {
		t.Fatalf("turn end of the reviewer = %v, %v, want the review failed", ok, err)
	}
	stored, _ := s.FindSession("main")
	if stored.AgentReview.State != AgentReviewFailed {
		t.Fatalf("stored state = %v, want failed", stored.AgentReview.State)
	}
	if ok, err := s.FailAgentReviewBy("rev", s.SessionIncarnation("rev")); ok || err != nil {
		t.Fatalf("second turn end = %v, %v, want nothing changed", ok, err)
	}
	if ok, err := s.FinishAgentReview("main", "rev", s.SessionIncarnation("rev"), "aaa", AgentReviewApproved, "late", time.Unix(9, 0)); ok || err != nil {
		t.Fatalf("late verdict on a failed review = %v, %v, want refused", ok, err)
	}
}

func TestFailAgentReviewByKeepsAReviewerWhoGaveItsVerdict(t *testing.T) {
	s, _ := reviewSetup(t)
	must(t, s.SetAgentReview("main", runningReview(s)))
	if ok, err := s.FinishAgentReview("main", "rev", s.SessionIncarnation("rev"), "aaa", AgentReviewApproved, "fine", time.Unix(9, 0)); !ok || err != nil {
		t.Fatalf("verdict = %v, %v, want recorded", ok, err)
	}
	if ok, err := s.FailAgentReviewBy("rev", s.SessionIncarnation("rev")); ok || err != nil {
		t.Fatalf("turn end after the verdict = %v, %v, want the approval kept", ok, err)
	}
	stored, _ := s.FindSession("main")
	if stored.AgentReview.State != AgentReviewApproved {
		t.Fatalf("stored state = %v, want approved", stored.AgentReview.State)
	}
}

func TestPullRequestRecordDropsAReviewOfAnotherPullRequest(t *testing.T) {
	s, _ := reviewSetup(t)
	other := runningReview(s)
	other.PullRequest = 8
	must(t, s.SetAgentReview("main", other))

	sess, _ := s.FindSession("main")
	if got := sess.PullRequestRecord().Review; got != nil {
		t.Fatalf("record of pull request 7 shows the review of pull request 8: %+v", got)
	}
}

func mustRemoveSession(t *testing.T, s *State, name string) {
	t.Helper()
	if _, err := s.RemoveSession(name); err != nil {
		t.Fatal(err)
	}
}

func TestFailAgentReviewByKeepsTheReviewOfAnotherIncarnation(t *testing.T) {
	s, _ := reviewSetup(t)
	must(t, s.SetAgentReview("main", runningReview(s)))
	if ok, err := s.FailAgentReviewBy("rev", s.SessionIncarnation("rev")+"-replaced"); ok || err != nil {
		t.Fatalf("turn end of a replaced reviewer = %v, %v, want nothing changed", ok, err)
	}
	stored, _ := s.FindSession("main")
	if stored.AgentReview.State != AgentReviewRunning {
		t.Fatalf("stored state = %v, want running", stored.AgentReview.State)
	}
}
