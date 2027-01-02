package state

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
)

func registerDocsAndMail(t *testing.T, s *State) {
	t.Helper()
	if err := s.AddMCPServers([]mcp.Record{
		{Name: "docs", Transport: "stdio", Command: "docs-mcp", Status: mcp.StatusPending},
		{Name: "post", Transport: "stdio", Command: "post-mcp", Status: mcp.StatusPending},
	}); err != nil {
		t.Fatal(err)
	}
}

func addSessionForUse(t *testing.T, s *State, sess Session) {
	t.Helper()
	if err := s.AddSessionInSlot(sess, nil); err != nil {
		t.Fatal(err)
	}
}

func TestAgentSetDecidesWhatTheAgentKeeps(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	registerDocsAndMail(t, s)
	if err := s.SetMCPAgentUse("builder", "docs", true); err != nil {
		t.Fatal(err)
	}
	if got := s.ActiveMCPNames("builder", "", ""); !slices.Equal(got, []string{"docs"}) {
		t.Fatalf("active names = %v, want only docs", got)
	}
}

func TestAgentWithoutDeclaredSetKeepsNothing(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	registerDocsAndMail(t, s)
	if got := s.ActiveMCPNames("builder", "", ""); len(got) != 0 {
		t.Fatalf("active names = %v, want none for an agent that declared no set", got)
	}
}

func TestSessionWithoutAgentKeepsTheDefaultSet(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	registerDocsAndMail(t, s)
	if err := s.SetMCPDefaultUse("docs", true); err != nil {
		t.Fatal(err)
	}
	if got := s.ActiveMCPNames("", "", ""); !slices.Equal(got, []string{"docs"}) {
		t.Fatalf("active names = %v, want the default set docs", got)
	}
	if got := s.ActiveMCPNames("builder", "", ""); len(got) != 0 {
		t.Fatalf("active names = %v, want the default set left to sessions without agent", got)
	}
}

func TestSubAgentInheritsItsParentsSetUnlessItDeclaresItsOwn(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	registerDocsAndMail(t, s)
	if err := s.SetMCPAgentUse("builder", "docs", true); err != nil {
		t.Fatal(err)
	}
	addSessionForUse(t, s, Session{Name: "parent", Agent: "builder"})
	if got := s.ActiveMCPNames("", "parent", "child"); !slices.Equal(got, []string{"docs"}) {
		t.Fatalf("inherited names = %v, want the parent's docs", got)
	}
	if err := s.SetMCPAgentUse("worker", "post", true); err != nil {
		t.Fatal(err)
	}
	if got := s.ActiveMCPNames("worker", "parent", "child"); !slices.Equal(got, []string{"post"}) {
		t.Fatalf("own names = %v, want the worker's own mail", got)
	}
}

func TestSubAgentInheritsTheParentsCut(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	registerDocsAndMail(t, s)
	if err := s.SetMCPAgentUse("builder", "docs", true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetMCPAgentUse("builder", "post", true); err != nil {
		t.Fatal(err)
	}
	addSessionForUse(t, s, Session{Name: "parent", Agent: "builder"})
	if err := s.SetSessionMCPCut("parent", "docs", true); err != nil {
		t.Fatal(err)
	}
	if got := s.ActiveMCPNames("", "parent", "child"); !slices.Equal(got, []string{"post"}) {
		t.Fatalf("inherited names = %v, want the parent's cut applied", got)
	}
}

func TestSessionCutRemovesTheServerForThatSessionOnly(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	registerDocsAndMail(t, s)
	for _, server := range []string{"docs", "post"} {
		if err := s.SetMCPAgentUse("builder", server, true); err != nil {
			t.Fatal(err)
		}
	}
	addSessionForUse(t, s, Session{Name: "cut", Agent: "builder"})
	addSessionForUse(t, s, Session{Name: "plain", Agent: "builder"})
	if err := s.SetSessionMCPCut("cut", "docs", true); err != nil {
		t.Fatal(err)
	}
	if got := s.ActiveMCPNames("builder", "", "cut"); !slices.Equal(got, []string{"post"}) {
		t.Fatalf("cut session names = %v, want mail only", got)
	}
	if got := s.ActiveMCPNames("builder", "", "plain"); !slices.Equal(got, []string{"docs", "post"}) {
		t.Fatalf("other session names = %v, want the agent's full set", got)
	}
}

func TestSessionCutCanBeLiftedAgain(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	registerDocsAndMail(t, s)
	if err := s.SetMCPAgentUse("builder", "docs", true); err != nil {
		t.Fatal(err)
	}
	addSessionForUse(t, s, Session{Name: "s1", Agent: "builder"})
	if err := s.SetSessionMCPCut("s1", "docs", true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSessionMCPCut("s1", "docs", false); err != nil {
		t.Fatal(err)
	}
	if got := s.ActiveMCPNames("builder", "", "s1"); !slices.Equal(got, []string{"docs"}) {
		t.Fatalf("names after lifting the cut = %v, want docs back", got)
	}
}

func TestRemovingAServerPrunesItsUseEverywhere(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	registerDocsAndMail(t, s)
	if err := s.SetMCPAgentUse("builder", "docs", true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetMCPDefaultUse("docs", true); err != nil {
		t.Fatal(err)
	}
	addSessionForUse(t, s, Session{Name: "s1", Agent: "builder"})
	if err := s.SetSessionMCPCut("s1", "docs", true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RemoveMCPServer("docs"); err != nil {
		t.Fatal(err)
	}
	agentUses, defaults := s.MCPUseSnapshot()
	sess, _ := s.FindSession("s1")
	if slices.Contains(agentUses["builder"], "docs") || slices.Contains(defaults, "docs") || slices.Contains(sess.MCPOff, "docs") {
		t.Fatalf("use after removal = %v / %v / %v, want docs gone everywhere", agentUses, defaults, sess.MCPOff)
	}
}

func TestMCPUseOfAnUnknownServerIsRefused(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	registerDocsAndMail(t, s)
	addSessionForUse(t, s, Session{Name: "s1"})
	checks := map[string]error{
		"agent":   s.SetMCPAgentUse("builder", "ghost", true),
		"default": s.SetMCPDefaultUse("ghost", true),
		"cut":     s.SetSessionMCPCut("s1", "ghost", true),
	}
	for scope, err := range checks {
		if !errors.Is(err, mcp.ErrUnknownServer) {
			t.Fatalf("%s use of an unknown server = %v, want ErrUnknownMCPServer", scope, err)
		}
	}
}

func TestSessionCutIsRefusedForAnUnknownSession(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	registerDocsAndMail(t, s)
	if err := s.SetSessionMCPCut("ghost", "docs", true); !errors.Is(err, errNoSession) {
		t.Fatalf("cut of an unknown session = %v, want errNoSession", err)
	}
}

func TestMCPUseSurvivesAReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	registerDocsAndMail(t, s)
	if err := s.SetMCPAgentUse("builder", "docs", true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetMCPDefaultUse("post", true); err != nil {
		t.Fatal(err)
	}
	addSessionForUse(t, s, Session{Name: "s1", Agent: "builder"})
	if err := s.SetSessionMCPCut("s1", "docs", true); err != nil {
		t.Fatal(err)
	}
	back, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	agentUses, defaults := back.MCPUseSnapshot()
	if !slices.Equal(agentUses["builder"], []string{"docs"}) || !slices.Equal(defaults, []string{"post"}) {
		t.Fatalf("reloaded sets = %v / %v, want builder docs and default mail", agentUses, defaults)
	}
	if got := back.ActiveMCPNames("builder", "", "s1"); len(got) != 0 {
		t.Fatalf("reloaded cut session names = %v, want the cut kept", got)
	}
}

func TestMCPUseIsRestoredWhenTheSaveFails(t *testing.T) {
	s, saving := stateWithFailingSave(t)
	*saving = false
	if err := s.SetMCPAgentUse("builder", "docs", true); !errors.Is(err, errSave) {
		t.Fatalf("agent use with a failing save = %v, want the save error", err)
	}
	if err := s.SetMCPDefaultUse("docs", true); !errors.Is(err, errSave) {
		t.Fatalf("default use with a failing save = %v, want the save error", err)
	}
	agentUses, defaults := s.MCPUseSnapshot()
	if len(agentUses["builder"]) != 0 || len(defaults) != 0 {
		t.Fatalf("sets after failed saves = %v / %v, want nothing kept", agentUses, defaults)
	}
}

func TestSessionCutIsRestoredWhenTheSaveFails(t *testing.T) {
	s, saving := stateWithFailingSave(t)
	addSessionForUse(t, s, Session{Name: "s1"})
	*saving = false
	if err := s.SetSessionMCPCut("s1", "docs", true); !errors.Is(err, errSave) {
		t.Fatalf("cut with a failing save = %v, want the save error", err)
	}
	if sess, _ := s.FindSession("s1"); len(sess.MCPOff) != 0 {
		t.Fatalf("cuts after a failed save = %v, want none", sess.MCPOff)
	}
}

func TestParentLoopDoesNotHangTheResolution(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	registerDocsAndMail(t, s)
	addSessionForUse(t, s, Session{Name: "a", Parent: "b"})
	addSessionForUse(t, s, Session{Name: "b", Parent: "a"})
	if got := s.ActiveMCPNames("", "a", ""); len(got) != 0 {
		t.Fatalf("names of a parent loop = %v, want none", got)
	}
}

func TestAlwaysLoadSurvivesAReload(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	registerDocsAndMail(t, s)
	if err := s.SetMCPAlwaysLoad("docs", true); err != nil {
		t.Fatal(err)
	}
	back, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	if got := back.MCPAlwaysLoaded(); !slices.Equal(got, []string{"docs"}) {
		t.Fatalf("reloaded always load = %v, want docs", got)
	}
}

func TestAlwaysLoadCanBeLiftedAgain(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	registerDocsAndMail(t, s)
	if err := s.SetMCPAlwaysLoad("docs", true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetMCPAlwaysLoad("docs", false); err != nil {
		t.Fatal(err)
	}
	if got := s.MCPAlwaysLoaded(); len(got) != 0 {
		t.Fatalf("always load after lifting = %v, want none", got)
	}
}

func TestAlwaysLoadOfAnUnknownServerIsRefused(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	registerDocsAndMail(t, s)
	if err := s.SetMCPAlwaysLoad("ghost", true); !errors.Is(err, mcp.ErrUnknownServer) {
		t.Fatalf("always load of an unknown server = %v, want ErrUnknownServer", err)
	}
	if got := s.MCPAlwaysLoaded(); len(got) != 0 {
		t.Fatalf("always load after a refusal = %v, want none", got)
	}
}

func TestRemovingAServerForgetsItsAlwaysLoad(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	registerDocsAndMail(t, s)
	if err := s.SetMCPAlwaysLoad("docs", true); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RemoveMCPServer("docs"); err != nil {
		t.Fatal(err)
	}
	if got := s.MCPAlwaysLoaded(); len(got) != 0 {
		t.Fatalf("always load of a removed server = %v, want none", got)
	}
}

func TestAlwaysLoadIsRestoredWhenTheSaveFails(t *testing.T) {
	s, saving := stateWithFailingSave(t)
	*saving = false
	if err := s.SetMCPAlwaysLoad("docs", true); !errors.Is(err, errSave) {
		t.Fatalf("always load with a failing save = %v, want the save error", err)
	}
	if got := s.MCPAlwaysLoaded(); len(got) != 0 {
		t.Fatalf("always load after a failed save = %v, want none", got)
	}
}

func TestCapturedAlwaysLoadIsBroughtBackByRestore(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	registerDocsAndMail(t, s)
	if err := s.SetMCPAlwaysLoad("docs", true); err != nil {
		t.Fatal(err)
	}
	previous := s.CaptureMCPUse()
	if err := s.SetMCPAlwaysLoad("docs", false); err != nil {
		t.Fatal(err)
	}
	if err := s.RestoreMCPUse(previous); err != nil {
		t.Fatal(err)
	}
	if got := s.MCPAlwaysLoaded(); !slices.Equal(got, []string{"docs"}) {
		t.Fatalf("always load after restore = %v, want docs", got)
	}
}
