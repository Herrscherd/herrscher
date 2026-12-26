package host

import (
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktreerules"
)

func turnEndTarget(work string) sessionGitTarget {
	return sessionGitTarget{name: "alpha", dir: work, session: state.Session{Dir: work}, rules: worktreerules.Rules{}}
}

func TestTurnEndPushNeverPushesAForbiddenBranch(t *testing.T) {
	work, bare := gitFixture(t)
	gitIn(t.Context(), t, work, "checkout", "-q", "-B", "release/1")
	sessionforgetest.Commit(t, work, "on release\n")
	before := refOnBare(t, bare, "release/1")

	if err := turnEndPush(t.Context(), turnEndTarget(work)); err == nil {
		t.Fatal("turn-end push of release/1 succeeded")
	}
	if got := refOnBare(t, bare, "release/1"); got != before {
		t.Fatalf("origin release/1 moved from %q to %q", before, got)
	}
}

func TestTurnEndPushNeverPushesTheDefaultBranch(t *testing.T) {
	work, bare := gitFixture(t)
	gitIn(t.Context(), t, work, "checkout", "-q", "main")
	sessionforgetest.Commit(t, work, "on main\n")
	before := refOnBare(t, bare, "main")

	if err := turnEndPush(t.Context(), turnEndTarget(work)); err == nil {
		t.Fatal("turn-end push of main succeeded")
	}
	if got := refOnBare(t, bare, "main"); got != before {
		t.Fatalf("origin main moved from %q to %q", before, got)
	}
}

func TestTurnEndPushSendsTheBranchOfTheTurn(t *testing.T) {
	work, bare := gitFixture(t)
	newWipBranch(t, work)

	if err := turnEndPush(t.Context(), turnEndTarget(work)); err != nil {
		t.Fatal(err)
	}
	if branchOnBare(t, bare, "wip") == "" {
		t.Fatal("the branch of the turn was not pushed")
	}
}

func TestTurnEndPushIsSilentWhenNothingIsLeftToSend(t *testing.T) {
	work, _ := gitFixture(t)
	newWipBranch(t, work)
	if err := turnEndPush(t.Context(), turnEndTarget(work)); err != nil {
		t.Fatal(err)
	}

	if err := turnEndPush(t.Context(), turnEndTarget(work)); err != nil {
		t.Fatalf("a push with nothing to send failed: %v", err)
	}
}

func turnPushHub(t *testing.T, work string, update worktreerules.Update) *hub {
	t.Helper()
	st := alphaGitState(t, state.Session{Dir: work, Project: "app"})
	if err := st.SetProjectWorktreeRules("app", update, authz.PersonActor(authz.LocalPersonID), time.Now()); err != nil {
		t.Fatal(err)
	}
	return &hub{st: st, messages: clitext.NewMessages()}
}

func turnEndUpdate() worktreerules.Update {
	push := worktreerules.PushTurnEnd
	return worktreerules.Update{Push: &push}
}

func TestATurnEndPushNeedsTheRule(t *testing.T) {
	work, bare := gitFixture(t)
	h := turnPushHub(t, work, worktreerules.Update{})
	newWipBranch(t, work)

	h.pushAtTurnEnd("alpha")
	h.turnPushes.active.Wait()

	if refOnBare(t, bare, "wip") != "" {
		t.Fatal("a session without the turn-end rule pushed its branch")
	}
}

func TestATurnEndPushSendsTheBranchWithTheRule(t *testing.T) {
	work, bare := gitFixture(t)
	h := turnPushHub(t, work, turnEndUpdate())
	newWipBranch(t, work)

	h.pushAtTurnEnd("alpha")
	h.turnPushes.active.Wait()

	if branchOnBare(t, bare, "wip") == "" {
		t.Fatal("the turn-end push did not send the branch of the turn")
	}
}

func TestTwoTurnEndsPushTheSecondCommitToo(t *testing.T) {
	work, bare := gitFixture(t)
	h := turnPushHub(t, work, turnEndUpdate())
	newWipBranch(t, work)
	h.pushAtTurnEnd("alpha")
	sessionforgetest.Commit(t, work, "second turn\n")
	h.pushAtTurnEnd("alpha")
	h.turnPushes.active.Wait()

	if got, want := branchOnBare(t, bare, "wip"), gitOutput(t, work, "rev-parse", "HEAD"); got != want {
		t.Fatalf("origin wip is %q, want the last commit %q", got, want)
	}
}

func TestAClosingSessionGetsNoTurnEndPush(t *testing.T) {
	work, bare := gitFixture(t)
	h := turnPushHub(t, work, turnEndUpdate())
	newWipBranch(t, work)

	settle := h.BeginClose("alpha")
	h.pushAtTurnEnd("alpha")
	h.turnPushes.active.Wait()
	settle(nil)

	if refOnBare(t, bare, "wip") != "" {
		t.Fatal("a session being closed was pushed at turn end")
	}
}

func TestAStoppedHubStartsNoTurnEndPush(t *testing.T) {
	work, bare := gitFixture(t)
	h := turnPushHub(t, work, turnEndUpdate())
	newWipBranch(t, work)

	<-h.turnPushes.stop()
	h.pushAtTurnEnd("alpha")
	h.turnPushes.active.Wait()

	if refOnBare(t, bare, "wip") != "" {
		t.Fatal("a turn-end push started after the hub stopped")
	}
}

func TestACloseWaitsForTheRunningTurnEndPush(t *testing.T) {
	work, _ := gitFixture(t)
	h := turnPushHub(t, work, turnEndUpdate())
	if !h.turnPushes.request("alpha") {
		t.Fatal("the first push of the session was refused")
	}
	begun := make(chan func(error))
	go func() { begun <- h.BeginClose("alpha") }()

	select {
	case <-begun:
		t.Fatal("the close began while a push was running")
	case <-time.After(50 * time.Millisecond):
	}
	h.turnPushes.next("alpha")
	settle := <-begun
	settle(nil)
}
