package bridge

import (
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/timeline"
)

const leakedToken = "s3cr3tvalue"

func startedShell(command string) contracts.BackendEvent {
	call := &contracts.ToolCall{ID: "sh", Tool: "bash", Detail: command, Command: command, State: contracts.ToolCallStarted}
	return contracts.BackendEvent{Kind: backendKindTool, Tool: "bash", Detail: command, ToolCall: call}
}

func finishedShell(state contracts.ToolCallState) contracts.BackendEvent {
	return contracts.BackendEvent{Kind: backendKindToolDone, ToolCall: &contracts.ToolCall{ID: "sh", Tool: "bash", State: state}}
}

func receiveAll(guard *toolCallGuard, events ...contracts.BackendEvent) contracts.BackendEvent {
	var got contracts.BackendEvent
	for _, event := range events {
		got = guard.receive(event)
	}
	return got
}

func TestToolCommandLeavesWithItsSecretMasked(t *testing.T) {
	var guard toolCallGuard
	got := receiveAll(&guard, startedShell("go test ./... --token="+leakedToken))
	if strings.Contains(got.ToolCall.Command, leakedToken) {
		t.Fatalf("Command = %q, the secret must not leave the guard", got.ToolCall.Command)
	}
}

func TestToolDetailAndStatusTextAreMaskedWhenTheCommandIsSet(t *testing.T) {
	var guard toolCallGuard
	got := guard.receive(startedShell("go test ./... --token=" + leakedToken))
	if strings.Contains(got.Detail, leakedToken) || strings.Contains(got.ToolCall.Detail, leakedToken) {
		t.Fatalf("Detail %q and call detail %q must not keep the command", got.Detail, got.ToolCall.Detail)
	}
}

func TestToolDetailIsKeptWhenThereIsNoCommand(t *testing.T) {
	var guard toolCallGuard
	event := contracts.BackendEvent{Kind: backendKindTool, Tool: "read", Detail: "env.go", ToolCall: startedCall()}
	got := guard.receive(event)
	if got.Detail != "env.go" || got.ToolCall.Detail != "env.go" {
		t.Fatalf("Detail %q, call detail %q: want env.go kept", got.Detail, got.ToolCall.Detail)
	}
}

func TestToolCommandIsBoundedToItsLimit(t *testing.T) {
	var guard toolCallGuard
	got := receiveAll(&guard, startedShell(strings.Repeat("é", timeline.MaxCommandBytes)))
	if len(got.ToolCall.Command) > timeline.MaxCommandBytes || !strings.HasPrefix(strings.Repeat("é", timeline.MaxCommandBytes), got.ToolCall.Command) {
		t.Fatalf("Command has %d bytes, want a whole-character prefix of at most %d", len(got.ToolCall.Command), timeline.MaxCommandBytes)
	}
}

func TestASecretCutByTheBoundStaysMasked(t *testing.T) {
	var guard toolCallGuard
	prefix := strings.Repeat("x", timeline.MaxCommandBytes-12)
	got := receiveAll(&guard, startedShell(prefix+" --password='"+leakedToken+" tail'"))
	if strings.Contains(got.ToolCall.Command, leakedToken) {
		t.Fatalf("Command kept the secret after the cut: %q", got.ToolCall.Command[len(got.ToolCall.Command)-20:])
	}
}

func TestTestVerdictReadsTheWholeCommandNotItsCut(t *testing.T) {
	var guard toolCallGuard
	pipe := " | tail"
	long := "go test ./..." + strings.Repeat(" -v", timeline.MaxCommandBytes) + pipe
	receiveAll(&guard, startedShell(long), finishedShell(contracts.ToolCallSucceeded))
	if got := guard.tests.Verdict(true); got != "" {
		t.Fatalf("verdict %q, want none: the pipe past the cut makes the exit code say nothing", got)
	}
}

func TestTestVerdictOfAPassingRunReachesTheGuard(t *testing.T) {
	var guard toolCallGuard
	receiveAll(&guard, startedShell("go test ./core/..."), finishedShell(contracts.ToolCallSucceeded))
	if got := guard.tests.Verdict(true); got != contracts.TestsPassed {
		t.Fatalf("verdict %q, want passed", got)
	}
}
