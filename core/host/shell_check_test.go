package host

import (
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
)

func shellEvent(id string, command string, outcome contracts.ToolCallState) contracts.Event {
	return contracts.Event{ToolCall: &contracts.ToolCall{ID: id, Tool: "shell", State: outcome, Command: command}}
}

func turnEnd() contracts.Event {
	return contracts.Event{T: eventwire.EventReply, Done: true}
}

func tapShell(h *hub, session string, event contracts.Event) {
	h.shells.observe(session, event)
	if movesCheck(event) {
		h.syncCheck(session)
	}
}

func TestOpenShellsFollowsACheckFromItsStartToItsResult(t *testing.T) {
	var shells openShells
	shells.observe("alpha", shellEvent("c1", "make check", contracts.ToolCallStarted))
	if check, ok := shells.check("alpha"); !ok || check.Command != "make check" || check.State != "running" {
		t.Fatalf("check while running = %+v ok=%v", check, ok)
	}
	shells.observe("alpha", shellEvent("c1", "", contracts.ToolCallSucceeded))
	if check, _ := shells.check("alpha"); check.State != "passed" {
		t.Fatalf("check after success = %+v, want passed", check)
	}
}

func TestOpenShellsKeepsAFinishedCheckAfterItsTurnEnds(t *testing.T) {
	var shells openShells
	shells.observe("alpha", shellEvent("c1", "make check", contracts.ToolCallStarted))
	shells.observe("alpha", shellEvent("c1", "", contracts.ToolCallSucceeded))
	shells.observe("alpha", turnEnd())
	if check, ok := shells.check("alpha"); !ok || check.State != "passed" {
		t.Fatalf("check after the turn ended = %+v ok=%v, want passed", check, ok)
	}
}

func TestOpenShellsDropsARunningCheckWhenItsTurnEnds(t *testing.T) {
	var shells openShells
	shells.observe("alpha", shellEvent("c1", "make check", contracts.ToolCallStarted))
	shells.observe("alpha", turnEnd())
	if _, ok := shells.check("alpha"); ok {
		t.Fatal("running check still reported after the turn ended")
	}
}

func TestPreReviewKeepsAPassedCheckAfterItsTurnEnds(t *testing.T) {
	st := sessionforgetest.State(t, changesFixtureRepo(t), "")
	reg := reviewRegistry(t, st)
	h := &hub{st: st}
	tapShell(h, "alpha", shellEvent("c1", "make check", contracts.ToolCallStarted))
	tapShell(h, "alpha", shellEvent("c1", "", contracts.ToolCallSucceeded))
	tapShell(h, "alpha", turnEnd())

	got := string(changesJSON(t, reg)["preReview"])
	if !strings.Contains(got, `"check":{"command":"make check","state":"passed"}`) {
		t.Fatalf("preReview = %s, want the passed check after the turn", got)
	}
}

func TestPreReviewDropsARunningCheckWhenItsTurnEnds(t *testing.T) {
	st := sessionforgetest.State(t, changesFixtureRepo(t), "")
	reg := reviewRegistry(t, st)
	h := &hub{st: st}
	tapShell(h, "alpha", shellEvent("c1", "make check", contracts.ToolCallStarted))
	tapShell(h, "alpha", turnEnd())

	if _, present := changesJSON(t, reg)["preReview"]; present {
		t.Fatal("preReview still shows a check that was running when its turn ended")
	}
}
