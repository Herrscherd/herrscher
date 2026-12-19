package state

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestMCPListingSnapshotReadsServersAndSetsTogether(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	registerDocsAndMail(t, s)
	if err := s.SetMCPDefaultUse("post", true); err != nil {
		t.Fatal(err)
	}
	if err := s.SetMCPAgentUse("builder", "docs", true); err != nil {
		t.Fatal(err)
	}
	listing := s.MCPListingSnapshot()
	names := make([]string, 0, len(listing.Servers))
	for idx := range listing.Servers {
		names = append(names, listing.Servers[idx].Name)
	}
	if !slices.Equal(names, []string{"docs", "post"}) {
		t.Fatalf("servers = %v, want docs and post sorted by name", names)
	}
	if !slices.Equal(listing.Defaults, []string{"post"}) || !slices.Equal(listing.AgentUse["builder"], []string{"docs"}) {
		t.Fatalf("defaults = %v, agent use = %v", listing.Defaults, listing.AgentUse)
	}
}

func TestMCPListingSnapshotNeverMixesADefaultWithAServerItLacks(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	writerDone := make(chan struct{})
	go churnDocsServer(t, s, 200, writerDone)
	for {
		if name, ok := orphanDefault(s.MCPListingSnapshot()); !ok {
			t.Errorf("default %q is listed without its server in the same snapshot", name)
			<-writerDone
			return
		}
		select {
		case <-writerDone:
			return
		default:
		}
	}
}

func churnDocsServer(t *testing.T, s *State, rounds int, done chan<- struct{}) {
	t.Helper()
	defer close(done)
	for range rounds {
		if err := s.AddMCPServers([]MCPServer{{Name: "docs", Transport: "stdio", Command: "docs-mcp", Status: MCPPending}}); err != nil {
			t.Error(err)
			return
		}
		if err := s.SetMCPDefaultUse("docs", true); err != nil {
			t.Error(err)
			return
		}
		if _, err := s.RemoveMCPServer("docs"); err != nil {
			t.Error(err)
			return
		}
	}
}

func orphanDefault(listing MCPListing) (string, bool) {
	for _, name := range listing.Defaults {
		if !slices.ContainsFunc(listing.Servers, func(server MCPServer) bool { return server.Name == name }) {
			return name, false
		}
	}
	return "", true
}
