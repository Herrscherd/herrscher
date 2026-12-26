package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
)

func shellEvent(id string, command string, outcome contracts.ToolCallState) contracts.Event {
	return contracts.Event{ToolCall: &contracts.ToolCall{ID: id, Tool: "shell", State: outcome, Command: command}}
}

func TestOpenShellsFollowsTheCheckOfATurnUntilItEnds(t *testing.T) {
	var shells openShells
	shells.observe("alpha", shellEvent("c1", "make check", contracts.ToolCallStarted))
	if check, ok := shells.check("alpha"); !ok || check.Command != "make check" || check.State != "running" {
		t.Fatalf("check while running = %+v ok=%v", check, ok)
	}
	shells.observe("alpha", shellEvent("c1", "", contracts.ToolCallSucceeded))
	if check, _ := shells.check("alpha"); check.State != "passed" {
		t.Fatalf("check after success = %+v, want passed", check)
	}
	shells.observe("alpha", contracts.Event{T: eventwire.EventReply, Done: true})
	if _, ok := shells.check("alpha"); ok {
		t.Fatal("check still reported after the turn ended")
	}
}
