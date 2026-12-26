package sessionstore

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func TestABridgeRecallsFromTheMemoryRootsBeforeThePlacement(t *testing.T) {
	recorded := state.Session{
		Name: "demo", Incarnation: "i1", ChannelID: "c1", Host: "box", Worktree: "/wt/demo", Dir: "/wt/demo/sub", Cmd: "banyan --fast",
		Project: "game", MemoryProject: "neublox", ProjectPinned: true, Agent: "scout", MemoryAgent: "tui",
		Backend: "stream", Vendor: "banyan", Account: "work", ModelID: "opal-5", Extractor: "cedar", Journal: "/log/demo",
		ConsolidateEvery: 4, ResumeToken: "r1", Approvals: "ask",
	}
	want := supervisor.Session{
		Name: "demo", Incarnation: "i1", ChannelID: "c1", Host: "box", Worktree: "/wt/demo", Dir: "/wt/demo/sub", Command: "banyan --fast",
		Project: "neublox", ProjectPinned: true, Agent: "tui",
		Backend: "stream", Vendor: "banyan", Account: "work", Model: "opal-5", Extractor: "cedar", Journal: "/log/demo",
		ConsolidateEvery: 4, ResumeToken: "r1", Approvals: "ask",
	}
	if got := Supervised(recorded); got != want {
		t.Fatalf("supervised session = %+v, want %+v", got, want)
	}
}

func TestABridgeWithoutMemoryRootsTakesThePlacementOfItsSession(t *testing.T) {
	got := Supervised(state.Session{Name: "demo", Project: "game", Agent: "scout", Worktree: "/wt/demo"})
	want := supervisor.Session{Name: "demo", Project: "game", Agent: "scout", Worktree: "/wt/demo", Dir: "/wt/demo"}
	if got != want {
		t.Fatalf("supervised session = %+v, want %+v", got, want)
	}
}
