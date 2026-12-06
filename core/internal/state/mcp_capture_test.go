package state

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestRestoreMCPUseLeavesAnAgentWithoutDeclaredSetWithoutOne(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	registerDocsAndMail(t, s)
	before := s.CaptureMCPUse()
	if err := s.SetMCPAgentUse("builder", "docs", false); err != nil {
		t.Fatal(err)
	}
	if err := s.RestoreMCPUse(before); err != nil {
		t.Fatal(err)
	}
	agentUses, _ := s.MCPUseSnapshot()
	if _, declared := agentUses["builder"]; declared {
		t.Fatalf("agent sets = %v, want builder back without a declared set", agentUses)
	}
}

func TestRestoreMCPUseGivesBackTheDeclaredSetAsItWas(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	registerDocsAndMail(t, s)
	if err := s.SetMCPAgentUse("builder", "docs", true); err != nil {
		t.Fatal(err)
	}
	before := s.CaptureMCPUse()
	if err := s.SetMCPAgentUse("builder", "mail", true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetMCPAgentUse("builder", "docs", false); err != nil {
		t.Fatal(err)
	}
	if err := s.RestoreMCPUse(before); err != nil {
		t.Fatal(err)
	}
	agentUses, _ := s.MCPUseSnapshot()
	if !slices.Equal(agentUses["builder"], []string{"docs"}) {
		t.Fatalf("agent sets = %v, want builder back on docs only", agentUses)
	}
}

func TestRestoreMCPUseGivesBackTheDefaultSetAndTheSessionCuts(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	registerDocsAndMail(t, s)
	addSessionForUse(t, s, Session{Name: "s1"})
	for _, server := range []string{"docs", "mail"} {
		if err := s.SetMCPDefaultUse(server, true); err != nil {
			t.Fatal(err)
		}
	}
	before := s.CaptureMCPUse()
	if err := s.SetMCPDefaultUse("docs", false); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSessionMCPCut("s1", "mail", true); err != nil {
		t.Fatal(err)
	}
	if err := s.RestoreMCPUse(before); err != nil {
		t.Fatal(err)
	}
	if _, defaults := s.MCPUseSnapshot(); !slices.Equal(defaults, []string{"docs", "mail"}) {
		t.Fatalf("default set = %v, want docs and mail back", defaults)
	}
	if got := s.ActiveMCPNames("", "", "s1"); !slices.Equal(got, []string{"docs", "mail"}) {
		t.Fatalf("session s1 keeps %v, want its cut given back", got)
	}
}
