package state

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/selftools"
)

func TestSessionCutOfHerrscherStaysOnThatSession(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	registerDocsAndMail(t, s)
	addSessionForUse(t, s, Session{Name: "one"})
	addSessionForUse(t, s, Session{Name: "two"})
	if err := s.SetSessionMCPCut("one", selftools.ServerName, true); err != nil {
		t.Fatal(err)
	}
	if !s.SelfToolsCut("one") {
		t.Fatal("session one keeps its self tools, want them cut")
	}
	if s.SelfToolsCut("two") {
		t.Fatal("session two lost its self tools, want only session one cut")
	}
}

func TestSessionCutOfHerrscherCanBeLiftedAgain(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	addSessionForUse(t, s, Session{Name: "one"})
	if err := s.SetSessionMCPCut("one", selftools.ServerName, true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSessionMCPCut("one", selftools.ServerName, false); err != nil {
		t.Fatal(err)
	}
	if s.SelfToolsCut("one") {
		t.Fatal("session one still cuts its self tools after they were lifted")
	}
}

func TestSessionCutRefusesAnUnknownNameOtherThanHerrscher(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	addSessionForUse(t, s, Session{Name: "one"})
	if err := s.SetSessionMCPCut("one", "ghost", true); !errors.Is(err, mcp.ErrUnknownServer) {
		t.Fatalf("cut of an unknown server = %v, want mcp.ErrUnknownServer", err)
	}
}

func TestAgentAndDefaultSetsStillRefuseHerrscher(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := s.SetMCPAgentUse("builder", selftools.ServerName, true); !errors.Is(err, mcp.ErrUnknownServer) {
		t.Fatalf("agent set of herrscher = %v, want mcp.ErrUnknownServer", err)
	}
	if err := s.SetMCPDefaultUse(selftools.ServerName, true); !errors.Is(err, mcp.ErrUnknownServer) {
		t.Fatalf("default set of herrscher = %v, want mcp.ErrUnknownServer", err)
	}
}

func TestServedNamesIgnoreTheSessionsOwnCut(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	registerDocsAndMail(t, s)
	if err := s.SetMCPDefaultUse("docs", true); err != nil {
		t.Fatal(err)
	}
	addSessionForUse(t, s, Session{Name: "one"})
	if err := s.SetSessionMCPCut("one", "docs", true); err != nil {
		t.Fatal(err)
	}
	if got := s.ServedMCPNames("", ""); !slices.Equal(got, []string{"docs"}) {
		t.Fatalf("served names = %v, want docs kept before the session cut", got)
	}
	if got := s.ActiveMCPNames("", "", "one"); len(got) != 0 {
		t.Fatalf("active names = %v, want none once the session cut docs", got)
	}
}
