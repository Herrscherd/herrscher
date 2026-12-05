package bridge

import (
	"log/slog"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

func TestRefusedToolCallsOfATurnAreLoggedOnce(t *testing.T) {
	buf := &syncBuffer{}
	guard := toolCallGuard{log: obs.NewLogger(buf, slog.LevelDebug)}
	refused := contracts.BackendEvent{Kind: backendKindText, Detail: "hello", ToolCall: startedCall()}
	for range 3 {
		guard.receive(refused)
	}
	guard.report()
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("log has %d lines, want one line for the turn:\n%s", len(lines), buf.String())
	}
	if !strings.Contains(lines[0], "count=3") {
		t.Fatalf("log line %q does not count the three refusals", lines[0])
	}
}

func TestTurnWithoutRefusedToolCallsLogsNothing(t *testing.T) {
	buf := &syncBuffer{}
	guard := toolCallGuard{log: obs.NewLogger(buf, slog.LevelDebug)}
	guard.receive(contracts.BackendEvent{Kind: backendKindTool, Tool: "read", Detail: "env.go", ToolCall: startedCall()})
	guard.report()
	if buf.Len() != 0 {
		t.Fatalf("log = %q, want nothing for a turn with no refusal", buf.String())
	}
}
