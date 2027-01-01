package state

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/forge"
)

func reviewSetup(t *testing.T) (*State, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	must(t, s.AddSessionInSlot(Session{Name: "main"}, nil))
	must(t, s.AddSessionInSlot(Session{Name: "rev"}, nil))
	must(t, s.RecordPullRequest("main", forge.PullRequestRecord{Number: 7, State: contracts.PullRequestOpen, HeadSHA: "aaa"}))
	return s, path
}

func runningReview(s *State) *forge.AgentReview {
	return &forge.AgentReview{PullRequest: 7, Session: "rev", Incarnation: s.SessionIncarnation("rev"), Agent: "relecteur", Commit: "aaa", State: forge.AgentReviewRunning, At: time.Unix(1, 0)}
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

	if got := s.SettleAgentReview(review); got.State != forge.AgentReviewFailed {
		t.Fatalf("settled state of a killed reviewer still listed = %v, want failed", got.State)
	}
}

func TestSettleAgentReviewKeepsARunningReviewWhoseReviewerIsAtRest(t *testing.T) {
	s, _ := reviewSetup(t)
	review := runningReview(s)
	must(t, s.SetAgentReview("main", review))
	s.SetSessionLiveness(liveOnly("rev", "main"))

	if got := s.SettleAgentReview(review); got.State != forge.AgentReviewRunning {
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
	if got := reloaded.SettleAgentReview(stored.AgentReview); got.State != forge.AgentReviewFailed {
		t.Fatalf("settled state before the reviewer is back = %v, want failed", got.State)
	}
	reloaded.SetSessionLiveness(liveOnly("rev"))
	if got := reloaded.SettleAgentReview(stored.AgentReview); got.State != forge.AgentReviewRunning {
		t.Fatalf("settled state after the reviewer is back = %v, want running", got.State)
	}
	again, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	kept, _ := again.FindSession("main")
	if kept.AgentReview.State != forge.AgentReviewRunning {
		t.Fatalf("stored state = %v, want the running review kept", kept.AgentReview.State)
	}
}

func TestSettleAgentReviewFailsARunningReviewWhoseReviewerIsGone(t *testing.T) {
	s, _ := reviewSetup(t)
	review := runningReview(s)
	must(t, s.SetAgentReview("main", review))

	if got := s.SettleAgentReview(review); got.State != forge.AgentReviewRunning {
		t.Fatalf("settled state with a live reviewer = %v, want running", got.State)
	}
	mustRemoveSession(t, s, "rev")
	if got := s.SettleAgentReview(review); got.State != forge.AgentReviewFailed {
		t.Fatalf("settled state after the reviewer is removed = %v, want failed", got.State)
	}
	if review.State != forge.AgentReviewRunning {
		t.Fatal("SettleAgentReview changed the stored review, it must only return the settled copy")
	}
}

func TestSettleAgentReviewFailsWhenTheReviewerWasReplacedWithTheSameName(t *testing.T) {
	s, _ := reviewSetup(t)
	review := runningReview(s)
	mustRemoveSession(t, s, "rev")
	must(t, s.AddSessionInSlot(Session{Name: "rev"}, nil))

	if got := s.SettleAgentReview(review); got.State != forge.AgentReviewFailed {
		t.Fatalf("settled state after a same-name reviewer replaced it = %v, want failed", got.State)
	}
}

func TestSettleAgentReviewKeepsAFinishedReviewWhoseReviewerIsGone(t *testing.T) {
	s, _ := reviewSetup(t)
	approved := runningReview(s)
	approved.State = forge.AgentReviewApproved
	mustRemoveSession(t, s, "rev")

	if got := s.SettleAgentReview(approved); got.State != forge.AgentReviewApproved {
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

	if ok, err := s.FinishAgentReview("main", "other", incarnation, "aaa", forge.AgentReviewApproved, "fine", nil, at); ok || err != nil {
		t.Fatalf("verdict from another session = %v, %v, want refused", ok, err)
	}
	if ok, err := s.FinishAgentReview("main", "rev", incarnation, "bbb", forge.AgentReviewApproved, "fine", nil, at); ok || err != nil {
		t.Fatalf("verdict on another commit = %v, %v, want refused", ok, err)
	}
	if ok, err := s.FinishAgentReview("main", "rev", incarnation, "aaa", forge.AgentReviewRunning, "fine", nil, at); ok || !errors.Is(err, forge.ErrAgentReviewState) {
		t.Fatalf("verdict running = %v, %v, want forge.ErrAgentReviewState", ok, err)
	}
	ok, err := s.FinishAgentReview("main", "rev", incarnation, "aaa", forge.AgentReviewChanges, "fix the bug", nil, at)
	must(t, err)
	if !ok {
		t.Fatal("verdict from the reviewer on the reviewed commit refused")
	}
	if ok, err := s.FinishAgentReview("main", "rev", incarnation, "aaa", forge.AgentReviewApproved, "again", nil, at); ok || err != nil {
		t.Fatalf("second verdict = %v, %v, want refused", ok, err)
	}
	final, _ := s.FindSession("main")
	if final.AgentReview.State != forge.AgentReviewChanges || final.AgentReview.Summary != "fix the bug" {
		t.Fatalf("stored review = %+v, want changes with its summary", final.AgentReview)
	}
}

func TestAgentReviewAxesAreReplacedByTheNextVerdict(t *testing.T) {
	s, path := reviewSetup(t)
	incarnation := s.SessionIncarnation("rev")
	at := time.Unix(9, 0)

	must(t, s.SetAgentReview("main", runningReview(s)))
	ok, err := s.FinishAgentReview("main", "rev", incarnation, "aaa", forge.AgentReviewChanges, "fix the bug", []forge.AxisRemarks{{Axis: forge.AxisBugs, Remarks: 1}}, at)
	must(t, err)
	if !ok {
		t.Fatal("first verdict refused")
	}
	if got := storedAxes(t, path); !slices.Equal(got, []forge.AxisRemarks{{Axis: forge.AxisBugs, Remarks: 1}}) {
		t.Fatalf("axes on disk after the first verdict = %v, want bugs=1", got)
	}

	must(t, s.SetAgentReview("main", runningReview(s)))
	ok, err = s.FinishAgentReview("main", "rev", incarnation, "aaa", forge.AgentReviewApproved, "fine", []forge.AxisRemarks{{Axis: forge.AxisQuality, Remarks: 2}}, at)
	must(t, err)
	if !ok {
		t.Fatal("second verdict refused")
	}
	if got := storedAxes(t, path); !slices.Equal(got, []forge.AxisRemarks{{Axis: forge.AxisQuality, Remarks: 2}}) {
		t.Fatalf("axes on disk after the second verdict = %v, want quality=2 alone", got)
	}
}

func storedAxes(t *testing.T, path string) []forge.AxisRemarks {
	t.Helper()
	reloaded, err := LoadState(path)
	must(t, err)
	sess, _ := reloaded.FindSession("main")
	if sess.AgentReview == nil {
		t.Fatal("no agent review on disk")
	}
	return sess.AgentReview.Axes
}

func TestRecordPullRequestKeepsTheAgentReviewAcrossAReload(t *testing.T) {
	s, path := reviewSetup(t)
	must(t, s.SetAgentReview("main", runningReview(s)))
	must(t, s.RefreshPullRequest("main", forge.PullRequestRecord{Number: 7, State: contracts.PullRequestOpen, HeadSHA: "bbb"}))

	reloaded, err := LoadState(path)
	must(t, err)
	sess, _ := reloaded.FindSession("main")
	if sess.AgentReview == nil || sess.AgentReview.Commit != "aaa" || sess.AgentReview.State != forge.AgentReviewRunning {
		t.Fatalf("review after a forge refresh and a reload = %+v, want the running review on aaa", sess.AgentReview)
	}
	if got := sess.PullRequestRecord().Review; got == nil || got.Commit != "aaa" {
		t.Fatalf("record review = %+v, want the stored review", got)
	}
}

func TestRecordPullRequestDropsAStoredAgentReviewOfAnotherPullRequest(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	stale := &forge.AgentReview{PullRequest: 7, Session: "rev", Commit: "aaa", State: forge.AgentReviewRunning}
	must(t, s.AddSessionInSlot(Session{Name: "main", AgentReview: stale}, nil))
	must(t, s.RecordPullRequest("main", forge.PullRequestRecord{Number: 8, State: contracts.PullRequestOpen, HeadSHA: "ccc"}))

	sess, _ := s.FindSession("main")
	if sess.AgentReview != nil {
		t.Fatalf("stored review after recording another pull request = %+v, want none", sess.AgentReview)
	}
}

func TestFinishAgentReviewRefusesAReviewerOfAnotherIncarnation(t *testing.T) {
	s, _ := reviewSetup(t)
	must(t, s.SetAgentReview("main", runningReview(s)))
	if ok, err := s.FinishAgentReview("main", "rev", s.SessionIncarnation("rev")+"-replaced", "aaa", forge.AgentReviewApproved, "fine", nil, time.Unix(9, 0)); ok || err != nil {
		t.Fatalf("verdict from another incarnation of the reviewer = %v, %v, want refused", ok, err)
	}
}

func TestSettleAgentReviewFailsWhenTheReviewerWasArchived(t *testing.T) {
	s, _ := reviewSetup(t)
	review := runningReview(s)
	must(t, s.SetAgentReview("main", review))
	must(t, s.SetArchived("rev", true))

	if got := s.SettleAgentReview(review); got.State != forge.AgentReviewFailed {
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
	if stored.AgentReview.State != forge.AgentReviewFailed {
		t.Fatalf("stored state = %v, want failed", stored.AgentReview.State)
	}
	if ok, err := s.FailAgentReviewBy("rev", s.SessionIncarnation("rev")); ok || err != nil {
		t.Fatalf("second turn end = %v, %v, want nothing changed", ok, err)
	}
	if ok, err := s.FinishAgentReview("main", "rev", s.SessionIncarnation("rev"), "aaa", forge.AgentReviewApproved, "late", nil, time.Unix(9, 0)); ok || err != nil {
		t.Fatalf("late verdict on a failed review = %v, %v, want refused", ok, err)
	}
}

func TestFailAgentReviewByKeepsAReviewerWhoGaveItsVerdict(t *testing.T) {
	s, _ := reviewSetup(t)
	must(t, s.SetAgentReview("main", runningReview(s)))
	if ok, err := s.FinishAgentReview("main", "rev", s.SessionIncarnation("rev"), "aaa", forge.AgentReviewApproved, "fine", nil, time.Unix(9, 0)); !ok || err != nil {
		t.Fatalf("verdict = %v, %v, want recorded", ok, err)
	}
	if ok, err := s.FailAgentReviewBy("rev", s.SessionIncarnation("rev")); ok || err != nil {
		t.Fatalf("turn end after the verdict = %v, %v, want the approval kept", ok, err)
	}
	stored, _ := s.FindSession("main")
	if stored.AgentReview.State != forge.AgentReviewApproved {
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
	if stored.AgentReview.State != forge.AgentReviewRunning {
		t.Fatalf("stored state = %v, want running", stored.AgentReview.State)
	}
}

func TestAReviewBeforeThePullRequestIsNotShownAsItsReview(t *testing.T) {
	s, _ := reviewSetup(t)
	must(t, s.AddSessionInSlot(Session{Name: "solo"}, nil))
	review := &forge.AgentReview{Session: "rev", Incarnation: s.SessionIncarnation("rev"), Agent: "relecteur", Commit: "bbb", State: forge.AgentReviewApproved, At: time.Unix(1, 0)}
	must(t, s.SetAgentReview("solo", review))
	sess, _ := s.FindSession("solo")
	if sess.AgentReview == nil {
		t.Fatal("review before the pull request is not kept for the verdict")
	}
	if got := sess.PullRequestRecord().Review; got != nil {
		t.Fatalf("pull request review = %+v, want none before the pull request", got)
	}
}
