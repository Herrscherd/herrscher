package tui

import (
	"errors"
	"slices"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/x/ansi"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const probeSizesJSON = `[{"part":"memory","tokens":1200},{"part":"identity","tokens":60}]`

func probeModel(t *testing.T, backend *fakeBackend) *model {
	t.Helper()
	backend.sessions = []contracts.SessionInfo{{Name: "api", ChannelID: "c", Backend: "claude"}}
	m := startedModel(backend)
	syncLoaded(m)
	m.handleWindowSize(tea.WindowSizeMsg{Width: 120, Height: 30})
	m.ensureTab("c")
	m.active = "c"
	return m
}

func rowNamed(view, name string) string {
	for _, line := range strings.Split(view, "\n") {
		if strings.Contains(line, name) {
			return line
		}
	}
	return ""
}

func TestOpeningContextAsksTheHostForTheBlockSizes(t *testing.T) {
	backend := &fakeBackend{replies: map[string]string{"session context --name api": probeSizesJSON}}
	m := probeModel(t, backend)
	m.Update(runCmd(m.runSlash("/context")))
	want := []string{"session", "context", "--name", "api"}
	if len(backend.dispatched) != 1 || !slices.Equal(backend.dispatched[0], want) {
		t.Fatalf("dispatched %v, want %v", backend.dispatched, want)
	}
}

func TestHostBlockSizesReplaceTheUnavailableRows(t *testing.T) {
	backend := &fakeBackend{replies: map[string]string{"session context --name api": probeSizesJSON}}
	m := probeModel(t, backend)
	m.Update(runCmd(m.runSlash("/context")))
	view := ansi.Strip(m.contextView())
	if memory := rowNamed(view, "memory"); !strings.Contains(memory, "~1.2k") || strings.Contains(memory, unavailable) {
		t.Fatalf("the memory row must show the host's estimate before any turn:\n%s", view)
	}
	if skills := rowNamed(view, "skills"); strings.Contains(skills, unavailable) {
		t.Fatalf("a host part the probe measured as absent reads 0, not n/a:\n%s", view)
	}
	if !strings.Contains(rowNamed(view, "files read"), unavailable) {
		t.Fatalf("a part the host does not write must stay n/a:\n%s", view)
	}
}

func TestFailedProbeKeepsTheRowsUnavailable(t *testing.T) {
	m := probeModel(t, &fakeBackend{})
	m.openContext()
	m.Update(contextProbeMsg{channel: "c", out: probeSizesJSON, err: errors.New("daemon down")})
	if memory := rowNamed(ansi.Strip(m.contextView()), "memory"); !strings.Contains(memory, unavailable) {
		t.Fatalf("a failed probe must not invent sizes, got row %q", memory)
	}
}

func TestBusyTabIsNotProbed(t *testing.T) {
	backend := &fakeBackend{}
	m := probeModel(t, backend)
	m.tabs["c"].busy = true
	m.Update(runCmd(m.runSlash("/context")))
	if len(backend.dispatched) != 0 {
		t.Fatalf("a busy tab must not be probed, dispatched %v", backend.dispatched)
	}
}

func TestMeasuredTabIsNotProbed(t *testing.T) {
	backend := &fakeBackend{}
	m := probeModel(t, backend)
	m.tabs["c"].measureInjected(contracts.Event{Done: true, Injected: []contracts.InjectedPart{{Part: contracts.ContextMemory, Tokens: 5}}})
	m.Update(runCmd(m.runSlash("/context")))
	if len(backend.dispatched) != 0 {
		t.Fatalf("a tab with a measured turn must not be probed, dispatched %v", backend.dispatched)
	}
}

func TestKAsksTheHostAgainWhileTheSizesAreKnown(t *testing.T) {
	backend := &fakeBackend{replies: map[string]string{"session context --name api": probeSizesJSON}}
	m := probeModel(t, backend)
	m.Update(runCmd(m.runSlash("/context")))
	m.Update(runCmd(m.handleContextKey(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("k")})))
	if len(backend.dispatched) != 2 {
		t.Fatalf("k dispatched %d probes, want a second one even though the sizes are known", len(backend.dispatched))
	}
}

func TestReopeningContextAfterAnAnswerDoesNotAskAgain(t *testing.T) {
	backend := &fakeBackend{replies: map[string]string{"session context --name api": probeSizesJSON}}
	m := probeModel(t, backend)
	m.Update(runCmd(m.runSlash("/context")))
	m.closeContext()
	m.Update(runCmd(m.runSlash("/context")))
	if len(backend.dispatched) != 1 {
		t.Fatalf("reopening /context dispatched %d probes, want 1: the sizes are known", len(backend.dispatched))
	}
}

func TestProbeAnswerDoesNotReplaceSizesMeasuredByATurn(t *testing.T) {
	m := probeModel(t, &fakeBackend{})
	tb := m.tabs["c"]
	stale := contextProbeMsg{channel: "c", out: probeSizesJSON, epoch: tb.sizesEpoch}
	tb.measureInjected(contracts.Event{Injected: []contracts.InjectedPart{{Part: contracts.ContextMemory, Tokens: 9999}}})
	m.Update(stale)
	if len(tb.injected) != 1 || tb.injected[0].Tokens != 9999 {
		t.Fatalf("a probe answer requested before a turn replaced its measured sizes: %+v", tb.injected)
	}
	m.Update(contextProbeMsg{channel: "c", out: probeSizesJSON, epoch: tb.sizesEpoch})
	if len(tb.injected) != 2 || tb.injected[0].Tokens != 1200 {
		t.Fatalf("a probe answer requested after the last turn must still apply: %+v", tb.injected)
	}
}
