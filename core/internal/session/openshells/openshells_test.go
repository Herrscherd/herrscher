package openshells

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
)

func call(id, command string, outcome contracts.ToolCallState) contracts.Event {
	return contracts.Event{ToolCall: &contracts.ToolCall{ID: id, Tool: "shell", State: outcome, Command: command}}
}

func checkEvent(command string, outcome contracts.ToolCallState) contracts.Event {
	return call("c1", command, outcome)
}

func turnEnd() contracts.Event {
	return contracts.Event{T: eventwire.EventReply, Done: true}
}

func TestOpenShellsFollowsACheckFromItsStartToItsResult(t *testing.T) {
	var shells Shells
	shells.Observe("alpha", checkEvent("make check", contracts.ToolCallStarted))
	if check, ok := shells.Check("alpha"); !ok || check.Command != "make check" || check.State != "running" {
		t.Fatalf("check while running = %+v ok=%v", check, ok)
	}
	shells.Observe("alpha", checkEvent("", contracts.ToolCallSucceeded))
	if check, _ := shells.Check("alpha"); check.State != "passed" {
		t.Fatalf("check after success = %+v, want passed", check)
	}
}

func TestOpenShellsKeepsAFinishedCheckAfterItsTurnEnds(t *testing.T) {
	var shells Shells
	shells.Observe("alpha", checkEvent("make check", contracts.ToolCallStarted))
	shells.Observe("alpha", checkEvent("", contracts.ToolCallSucceeded))
	shells.Observe("alpha", turnEnd())
	if check, ok := shells.Check("alpha"); !ok || check.State != "passed" {
		t.Fatalf("check after the turn ended = %+v ok=%v, want passed", check, ok)
	}
}

func TestOpenShellsDropsARunningCheckWhenItsTurnEnds(t *testing.T) {
	var shells Shells
	shells.Observe("alpha", checkEvent("make check", contracts.ToolCallStarted))
	shells.Observe("alpha", turnEnd())
	if _, ok := shells.Check("alpha"); ok {
		t.Fatal("running check still reported after the turn ended")
	}
}

func TestTakeReturnsTheLastCommandStillOpenThenForgetsTheSession(t *testing.T) {
	var shells Shells
	shells.Observe("alpha", call("c1", "make check", contracts.ToolCallStarted))
	shells.Observe("alpha", call("c2", "make build", contracts.ToolCallStarted))
	shells.Observe("alpha", call("c3", "make lint", contracts.ToolCallStarted))
	shells.Observe("alpha", call("c3", "", contracts.ToolCallSucceeded))
	if line := shells.Take("alpha"); line != "make build" {
		t.Fatalf("took %q, want the last command still open", line)
	}
	if line := shells.Take("alpha"); line != "" {
		t.Fatalf("took %q again, want nothing left", line)
	}
	if check, kept := shells.Check("alpha"); kept {
		t.Fatalf("check %+v kept after the session was taken", check)
	}
}

func TestARenamedSessionKeepsItsShells(t *testing.T) {
	var shells Shells
	shells.Observe("alpha", checkEvent("make check", contracts.ToolCallStarted))
	shells.Rename("alpha", "beta")
	if _, kept := shells.Check("alpha"); kept {
		t.Fatal("the former name still holds the check")
	}
	if check, kept := shells.Check("beta"); !kept || check.Command != "make check" {
		t.Fatalf("check of the new name = %+v, %v", check, kept)
	}
	if line := shells.Take("beta"); line != "make check" {
		t.Fatalf("took %q, want the open command under the new name", line)
	}
}

func TestAForgottenSessionHoldsNothing(t *testing.T) {
	var shells Shells
	shells.Observe("alpha", checkEvent("make check", contracts.ToolCallStarted))
	shells.Forget("alpha")
	if _, kept := shells.Check("alpha"); kept {
		t.Fatal("a forgotten session still holds its check")
	}
	if line := shells.Take("alpha"); line != "" {
		t.Fatalf("took %q from a forgotten session", line)
	}
}

func TestFollowsOnlyToolCallsAndTurnEnds(t *testing.T) {
	if !Follows(checkEvent("ls", contracts.ToolCallStarted)) || !Follows(turnEnd()) {
		t.Fatal("a tool call or the end of a turn is not followed")
	}
	if Follows(contracts.Event{T: eventwire.EventReply}) || Follows(contracts.Event{T: eventwire.EventBackendNotice, Done: true}) {
		t.Fatal("an event that opens or closes no command is followed")
	}
}
