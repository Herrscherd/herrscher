package host

import (
	"testing"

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
