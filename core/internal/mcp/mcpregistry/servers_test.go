package mcpregistry

import (
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const remoteServerURL = "https://docs.example.test/mcp"

func remoteWithoutOAuth(status mcp.Status) mcp.Record {
	return mcp.Record{Name: "docs", Transport: "http", URL: remoteServerURL, Status: status}
}

func serveRemote(t *testing.T, record mcp.Record) ([]string, mcp.Record, error) {
	t.Helper()
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.AddMCPServers([]mcp.Record{record}); err != nil {
		t.Fatalf("AddMCPServers: %v", err)
	}
	servers, err := NewCatalog(store, NewKeeper(t.TempDir())).Servers(t.Context(), Scope{})
	stored, _ := store.FindMCPServer(record.Name)
	names := make([]string, 0, len(servers))
	for _, server := range servers {
		names = append(names, server.Name)
	}
	return names, stored, err
}

func TestAConnectedRemoteServerWithoutOAuthIsServed(t *testing.T) {
	names, _, err := serveRemote(t, remoteWithoutOAuth(mcp.StatusConnected))
	if err != nil {
		t.Fatalf("Servers = %v, want the connected server served", err)
	}
	if len(names) != 1 || names[0] != "docs" {
		t.Fatalf("servers = %v, want the connected server", names)
	}
}

func TestAnUnconnectedRemoteServerWithoutOAuthIsLeftOutWithoutASignIn(t *testing.T) {
	names, stored, err := serveRemote(t, remoteWithoutOAuth(mcp.StatusPending))
	if err != nil {
		t.Fatalf("Servers = %v, want the unconnected server left out", err)
	}
	if len(names) != 0 {
		t.Fatalf("servers = %v, want none: the server is not connected", names)
	}
	if stored.Status != mcp.StatusPending || stored.Cause != "" {
		t.Fatalf("stored = status %q cause %q, want the record unchanged", stored.Status, stored.Cause)
	}
	if AwaitsSignIn(stored) {
		t.Fatal("an unconnected remote server without OAuth holds the turn")
	}
}

func TestAnUnreachableRemoteServerWithoutOAuthKeepsItsFailedState(t *testing.T) {
	record := remoteWithoutOAuth(mcp.StatusFailed)
	record.Cause, record.Journal = "unreachable", "connection refused"
	names, stored, err := serveRemote(t, record)
	if err != nil {
		t.Fatalf("Servers = %v, want the unreachable server left out", err)
	}
	if len(names) != 0 {
		t.Fatalf("servers = %v, want none: the server is unreachable", names)
	}
	if stored.Status != mcp.StatusFailed || stored.Cause != "unreachable" || stored.Journal != "connection refused" {
		t.Fatalf("stored = status %q cause %q journal %q, want the failed state kept", stored.Status, stored.Cause, stored.Journal)
	}
	if AwaitsSignIn(stored) {
		t.Fatal("an unreachable remote server without OAuth holds the turn")
	}
}

func TestResolveOfAnUnconnectedRemoteServerWithoutOAuthReturnsIt(t *testing.T) {
	record := remoteWithoutOAuth(mcp.StatusPending)
	server, err := resolveRecord(t.Context(), record, NewKeeper(t.TempDir()), false)
	if err != nil {
		t.Fatalf("Resolve = %v, want the server so that mcp connect can probe it", err)
	}
	if server.URL != remoteServerURL {
		t.Fatalf("URL = %q, want %q", server.URL, remoteServerURL)
	}
}

func TestACauseOAuthExpiredOnAServerWithoutOAuthDoesNotHoldTheTurn(t *testing.T) {
	record := remoteWithoutOAuth(mcp.StatusPending)
	record.Cause = CauseOAuthExpired
	if AwaitsSignIn(record) {
		t.Fatal("a server without OAuth holds the turn on a cause oauth_expired that no sign in can answer")
	}
}
