package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func toolTurn(m *model, size int) {
	tab := m.tabs["c"]
	m.settleCalls(tab, contracts.Event{T: eventwire.EventStatus, ToolCall: &contracts.ToolCall{ID: "a", Tool: "bash", State: contracts.ToolCallStarted}})
	m.settleCalls(tab, contracts.Event{T: eventwire.EventToolDone, ToolCall: &contracts.ToolCall{ID: "a", State: contracts.ToolCallSucceeded, OutputBytes: size}})
	m.settleCalls(tab, contracts.Event{T: eventwire.EventReply, Done: true})
}

func TestContextOverlayShowsTheToolOutputOfTheLastTurn(t *testing.T) {
	m := contextModel(t, 0)
	toolTurn(m, 41)
	view := ansi.Strip(m.contextView())
	for _, want := range []string{"tool output", "bash ~11", "~11"} {
		if !strings.Contains(view, want) {
			t.Fatalf("overlay must show %q for the last turn's sized output:\n%s", want, view)
		}
	}
}

func TestContextOverlayReadsNAForToolOutputWithoutSizes(t *testing.T) {
	m := contextModel(t, 0)
	toolTurn(m, 0)
	view := ansi.Strip(m.contextView())
	if !strings.Contains(view, "sizes of tool results") || strings.Contains(view, "bash ~") {
		t.Fatalf("a turn whose tools report no size must read n/a:\n%s", view)
	}
}
