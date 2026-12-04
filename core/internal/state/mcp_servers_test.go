package state

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestMCPServersRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	server := MCPServer{Name: "docs", Transport: "stdio", Command: "docs-mcp", Args: []string{"--read"}, EnvKeys: []string{"TOKEN"}, Status: MCPPending}
	if err := s.AddMCPServers([]MCPServer{server}); err != nil {
		t.Fatal(err)
	}
	back, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := back.FindMCPServer("docs")
	if !ok || got.Command != "docs-mcp" || got.Transport != "stdio" || len(got.Args) != 1 || len(got.EnvKeys) != 1 || got.EnvKeys[0] != "TOKEN" {
		t.Fatalf("server = %+v, ok %v; want the registered record back", got, ok)
	}
}

func TestAddMCPServersRefusesTheWholeBatchOnATakenName(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := s.AddMCPServers([]MCPServer{{Name: "docs", Transport: "stdio", Command: "a"}}); err != nil {
		t.Fatal(err)
	}
	err := s.AddMCPServers([]MCPServer{{Name: "mail", Transport: "http", URL: "https://x"}, {Name: "docs", Transport: "stdio", Command: "b"}})
	if !errors.Is(err, ErrMCPServerExists) {
		t.Fatalf("a batch with a taken name must be refused, got %v", err)
	}
	if got := s.SnapshotMCPServers(); len(got) != 1 || got[0].Command != "a" {
		t.Fatalf("the registry must stay as it was, got %+v", got)
	}
}

func TestRemoveAndUpdateMCPServerReportUnknownNames(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	if _, err := s.UpdateMCPServer("ghost", func(*MCPServer) {}); !errors.Is(err, ErrUnknownMCPServer) {
		t.Fatalf("update of an unknown server = %v, want ErrUnknownMCPServer", err)
	}
	found, err := s.RemoveMCPServer("ghost")
	if err != nil || found {
		t.Fatalf("remove of an unknown server = %v, %v; want false, nil", found, err)
	}
}

func TestSetMCPDisabledTurnsAServerOffAndBackOn(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := s.AddMCPServers([]MCPServer{{Name: "docs", Transport: "stdio", Command: "a", Status: MCPFailed, Cause: "exited", Journal: "boom"}}); err != nil {
		t.Fatal(err)
	}
	off, err := s.SetMCPDisabled("docs", true)
	if err != nil || off.Status != MCPDisabled || off.Cause != "" || off.Journal != "" {
		t.Fatalf("disable = %+v, %v; want disabled with the failure cleared", off, err)
	}
	on, err := s.SetMCPDisabled("docs", false)
	if err != nil || on.Status != MCPPending {
		t.Fatalf("enable = %+v, %v; want pending", on, err)
	}
	if _, err := s.SetMCPDisabled("ghost", true); !errors.Is(err, ErrUnknownMCPServer) {
		t.Fatalf("disable of an unknown server = %v, want ErrUnknownMCPServer", err)
	}
}
