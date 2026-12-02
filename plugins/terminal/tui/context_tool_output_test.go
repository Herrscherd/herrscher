package tui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func toolTurn(m *model, size *int) {
	tab := m.tabs["c"]
	m.settleCalls(tab, contracts.Event{T: eventwire.EventStatus, ToolCall: &contracts.ToolCall{ID: "a", Tool: "bash", State: contracts.ToolCallStarted}})
	m.settleCalls(tab, contracts.Event{T: eventwire.EventToolDone, ToolCall: &contracts.ToolCall{ID: "a", State: contracts.ToolCallSucceeded, OutputBytes: size}})
	m.settleCalls(tab, contracts.Event{T: eventwire.EventReply, Done: true})
}

func mixedTurn(m *model, size int) {
	tab := m.tabs["c"]
	m.settleCalls(tab, contracts.Event{T: eventwire.EventStatus, ToolCall: &contracts.ToolCall{ID: "a", Tool: "bash", State: contracts.ToolCallStarted}})
	m.settleCalls(tab, contracts.Event{T: eventwire.EventToolDone, ToolCall: &contracts.ToolCall{ID: "a", State: contracts.ToolCallSucceeded, OutputBytes: &size}})
	m.settleCalls(tab, contracts.Event{T: eventwire.EventStatus, ToolCall: &contracts.ToolCall{ID: "b", Tool: "bash", State: contracts.ToolCallStarted}})
	m.settleCalls(tab, contracts.Event{T: eventwire.EventToolDone, ToolCall: &contracts.ToolCall{ID: "b", State: contracts.ToolCallSucceeded}})
	m.settleCalls(tab, contracts.Event{T: eventwire.EventReply, Done: true})
}

func TestContextOverlayShowsTheToolOutputOfTheLastTurn(t *testing.T) {
	m := contextModel(t, 0)
	size := 41
	toolTurn(m, &size)
	view := ansi.Strip(m.contextView())
	for _, want := range []string{"tool output", "bash ~11", "~11"} {
		if !strings.Contains(view, want) {
			t.Fatalf("overlay must show %q for the last turn's sized output:\n%s", want, view)
		}
	}
}

func TestContextOverlayReadsNAForToolOutputWithoutSizes(t *testing.T) {
	m := contextModel(t, 0)
	toolTurn(m, nil)
	view := ansi.Strip(m.contextView())
	if !strings.Contains(view, "sizes of tool results") || strings.Contains(view, "bash ~") {
		t.Fatalf("a turn whose tools report no size must read n/a:\n%s", view)
	}
}

func TestContextOverlayCountsTheUnmeasuredCallsOfAMixedTurn(t *testing.T) {
	m := contextModel(t, 0)
	mixedTurn(m, 41)
	view := ansi.Strip(m.contextView())
	if !strings.Contains(view, "bash ~11") || !strings.Contains(view, "1 not measured") {
		t.Fatalf("a mixed turn must show its sized part and count its unmeasured calls:\n%s", view)
	}
}

func TestContextOverlayReadsNAForAToolWithOnlyUnmeasuredCalls(t *testing.T) {
	m := contextModel(t, 0)
	size := 41
	tab := m.tabs["c"]
	m.settleCalls(tab, contracts.Event{T: eventwire.EventStatus, ToolCall: &contracts.ToolCall{ID: "a", Tool: "bash", State: contracts.ToolCallStarted}})
	m.settleCalls(tab, contracts.Event{T: eventwire.EventToolDone, ToolCall: &contracts.ToolCall{ID: "a", State: contracts.ToolCallSucceeded, OutputBytes: &size}})
	m.settleCalls(tab, contracts.Event{T: eventwire.EventStatus, ToolCall: &contracts.ToolCall{ID: "b", Tool: "read", State: contracts.ToolCallStarted}})
	m.settleCalls(tab, contracts.Event{T: eventwire.EventToolDone, ToolCall: &contracts.ToolCall{ID: "b", State: contracts.ToolCallSucceeded}})
	m.settleCalls(tab, contracts.Event{T: eventwire.EventReply, Done: true})
	view := ansi.Strip(m.contextView())
	if !strings.Contains(view, "bash ~11") || !strings.Contains(view, "read n/a") || strings.Contains(view, "read 0") {
		t.Fatalf("a tool with no measured call must read n/a, not 0:\n%s", view)
	}
}

func TestContextOverlayEscapesTheToolNameInTheNote(t *testing.T) {
	m := contextModel(t, 0)
	size := 41
	tab := m.tabs["c"]
	hostile := "bash\x1b[31m"
	m.settleCalls(tab, contracts.Event{T: eventwire.EventStatus, ToolCall: &contracts.ToolCall{ID: "a", Tool: hostile, State: contracts.ToolCallStarted}})
	m.settleCalls(tab, contracts.Event{T: eventwire.EventToolDone, ToolCall: &contracts.ToolCall{ID: "a", State: contracts.ToolCallSucceeded, OutputBytes: &size}})
	m.settleCalls(tab, contracts.Event{T: eventwire.EventReply, Done: true})
	if view := m.contextView(); strings.Contains(view, "\x1b[31m") {
		t.Fatalf("tool name must be escaped in the note:\n%q", view)
	}
}
