package sessiongit

import (
	"log/slog"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit/sessiongittest"
	"github.com/Herrscherd/herrscher/core/internal/worktreerules"
)

const testPushLimit = time.Minute

type recorded map[string]Session

func (r recorded) Session(name string) (Session, bool) {
	session, ok := r[name]
	return session, ok
}

func TestTurnEndPushNeverPushesAForbiddenBranch(t *testing.T) {
	work, bare := sessiongittest.Pushed(t)
	gitenvtest.Git(t, work, "checkout", "-q", "-B", "release/1")
	sessionforgetest.Commit(t, work, "on release\n")
	before := sessiongittest.BranchHead(t, bare, "release/1")

	if err := pushUnsent(t.Context(), Session{Name: "alpha", Dir: work}, testPushLimit); err == nil {
		t.Fatal("turn-end push of release/1 succeeded")
	}
	if got := sessiongittest.BranchHead(t, bare, "release/1"); got != before {
		t.Fatalf("origin release/1 moved from %q to %q", before, got)
	}
}

func TestTurnEndPushNeverPushesTheDefaultBranch(t *testing.T) {
	work, bare := sessiongittest.Pushed(t)
	gitenvtest.Git(t, work, "checkout", "-q", "main")
	sessionforgetest.Commit(t, work, "on main\n")
	before := sessiongittest.BranchHead(t, bare, "main")

	if err := pushUnsent(t.Context(), Session{Name: "alpha", Dir: work}, testPushLimit); err == nil {
		t.Fatal("turn-end push of main succeeded")
	}
	if got := sessiongittest.BranchHead(t, bare, "main"); got != before {
		t.Fatalf("origin main moved from %q to %q", before, got)
	}
}

func TestTurnEndPushSendsTheBranchOfTheTurn(t *testing.T) {
	work, bare := sessiongittest.Pushed(t)
	sessiongittest.StartWip(t, work)

	if err := pushUnsent(t.Context(), Session{Name: "alpha", Dir: work}, testPushLimit); err != nil {
		t.Fatal(err)
	}
	if sessiongittest.BranchHead(t, bare, "wip") == "" {
		t.Fatal("the branch of the turn was not pushed")
	}
}

func TestTurnEndPushIsSilentWhenNothingIsLeftToSend(t *testing.T) {
	work, _ := sessiongittest.Pushed(t)
	sessiongittest.StartWip(t, work)
	session := Session{Name: "alpha", Dir: work}
	if err := pushUnsent(t.Context(), session, testPushLimit); err != nil {
		t.Fatal(err)
	}

	if err := pushUnsent(t.Context(), session, testPushLimit); err != nil {
		t.Fatalf("a push with nothing to send failed: %v", err)
	}
}

func turnPushes(work string, rules worktreerules.Rules) *TurnPushes {
	return NewTurnPushes(recorded{"alpha": {Name: "alpha", Dir: work, Rules: rules}}, testPushLimit, slog.New(slog.DiscardHandler))
}

func turnEndRules(t *testing.T) worktreerules.Rules {
	t.Helper()
	rules, err := worktreerules.Rules{}.Updated(worktreerules.Update{Push: new(worktreerules.PushTurnEnd)})
	if err != nil {
		t.Fatal(err)
	}
	return rules
}

func TestATurnEndPushNeedsTheRule(t *testing.T) {
	work, bare := sessiongittest.Pushed(t)
	pushes := turnPushes(work, worktreerules.Rules{})
	sessiongittest.StartWip(t, work)

	pushes.AtTurnEnd("alpha")
	pushes.active.Wait()

	if sessiongittest.BranchHead(t, bare, "wip") != "" {
		t.Fatal("a session without the turn-end rule pushed its branch")
	}
}

func TestATurnEndPushSendsTheBranchWithTheRule(t *testing.T) {
	work, bare := sessiongittest.Pushed(t)
	pushes := turnPushes(work, turnEndRules(t))
	sessiongittest.StartWip(t, work)

	pushes.AtTurnEnd("alpha")
	pushes.active.Wait()

	if sessiongittest.BranchHead(t, bare, "wip") == "" {
		t.Fatal("the turn-end push did not send the branch of the turn")
	}
}

func TestTwoTurnEndsPushTheSecondCommitToo(t *testing.T) {
	work, bare := sessiongittest.Pushed(t)
	pushes := turnPushes(work, turnEndRules(t))
	sessiongittest.StartWip(t, work)
	pushes.AtTurnEnd("alpha")
	sessionforgetest.Commit(t, work, "second turn\n")
	pushes.AtTurnEnd("alpha")
	pushes.active.Wait()

	if got, want := sessiongittest.BranchHead(t, bare, "wip"), gitenvtest.Git(t, work, "rev-parse", "HEAD"); got != want {
		t.Fatalf("origin wip is %q, want the last commit %q", got, want)
	}
}

func TestAHeldSessionGetsNoTurnEndPushUntilItIsReleased(t *testing.T) {
	work, bare := sessiongittest.Pushed(t)
	pushes := turnPushes(work, turnEndRules(t))
	sessiongittest.StartWip(t, work)

	release := pushes.Hold("alpha")
	pushes.AtTurnEnd("alpha")
	pushes.active.Wait()
	if sessiongittest.BranchHead(t, bare, "wip") != "" {
		t.Fatal("a held session was pushed at turn end")
	}

	release()
	pushes.AtTurnEnd("alpha")
	pushes.active.Wait()
	if sessiongittest.BranchHead(t, bare, "wip") == "" {
		t.Fatal("the session was not pushed once released")
	}
}

func TestStoppedPushesStartNoOther(t *testing.T) {
	work, bare := sessiongittest.Pushed(t)
	pushes := turnPushes(work, turnEndRules(t))
	sessiongittest.StartWip(t, work)

	<-pushes.Stop()
	pushes.AtTurnEnd("alpha")
	pushes.active.Wait()

	if sessiongittest.BranchHead(t, bare, "wip") != "" {
		t.Fatal("a turn-end push started after the stop")
	}
}
