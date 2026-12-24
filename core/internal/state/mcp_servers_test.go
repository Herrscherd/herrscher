package state

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

var errSave = errors.New("save refused")

func TestMCPServersRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	server := mcp.Record{Name: "docs", Transport: "stdio", Command: "docs-mcp", Args: []string{"--read"}, EnvKeys: []string{"TOKEN"}, Status: mcp.StatusPending}
	if err := s.AddMCPServers([]mcp.Record{server}); err != nil {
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
	if err := s.AddMCPServers([]mcp.Record{{Name: "docs", Transport: "stdio", Command: "a"}}); err != nil {
		t.Fatal(err)
	}
	err := s.AddMCPServers([]mcp.Record{{Name: "post", Transport: "http", URL: "https://x"}, {Name: "docs", Transport: "stdio", Command: "b"}})
	if !errors.Is(err, mcp.ErrServerExists) {
		t.Fatalf("a batch with a taken name must be refused, got %v", err)
	}
	if got := s.SnapshotMCPServers(); len(got) != 1 || got[0].Command != "a" {
		t.Fatalf("the registry must stay as it was, got %+v", got)
	}
}

func TestRemoveAndUpdateMCPServerReportUnknownNames(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	if _, err := s.UpdateMCPServer("ghost", func(*mcp.Record) {}); !errors.Is(err, mcp.ErrUnknownServer) {
		t.Fatalf("update of an unknown server = %v, want ErrUnknownMCPServer", err)
	}
	found, err := s.RemoveMCPServer("ghost")
	if err != nil || found {
		t.Fatalf("remove of an unknown server = %v, %v; want false, nil", found, err)
	}
}

func TestSetMCPDisabledTurnsAServerOffAndBackOn(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := s.AddMCPServers([]mcp.Record{{Name: "docs", Transport: "stdio", Command: "a", Status: mcp.StatusFailed, Cause: "exited", Journal: "boom"}}); err != nil {
		t.Fatal(err)
	}
	off, err := s.SetMCPDisabled("docs", true)
	if err != nil || off.Status != mcp.StatusDisabled || off.Cause != "" || off.Journal != "" {
		t.Fatalf("disable = %+v, %v; want disabled with the failure cleared", off, err)
	}
	on, err := s.SetMCPDisabled("docs", false)
	if err != nil || on.Status != mcp.StatusPending {
		t.Fatalf("enable = %+v, %v; want pending", on, err)
	}
	if _, err := s.SetMCPDisabled("ghost", true); !errors.Is(err, mcp.ErrUnknownServer) {
		t.Fatalf("disable of an unknown server = %v, want ErrUnknownMCPServer", err)
	}
}

func stateWithFailingSave(t *testing.T) (*State, *bool) {
	t.Helper()
	saving := true
	s := NewStateWith(filepath.Join(t.TempDir(), "state.json"), func(name string, data []byte, perm os.FileMode) error {
		if !saving {
			return errSave
		}
		return atomicfile.Write(name, data, perm)
	})
	if err := s.AddMCPServers([]mcp.Record{{Name: "docs", Transport: "stdio", Command: "a", Status: mcp.StatusPending}}); err != nil {
		t.Fatal(err)
	}
	return s, &saving
}

func TestAddMCPServersStaysOutOfMemoryWhenTheSaveFails(t *testing.T) {
	s, saving := stateWithFailingSave(t)
	*saving = false
	if err := s.AddMCPServers([]mcp.Record{{Name: "post", Transport: "stdio", Command: "b"}}); !errors.Is(err, errSave) {
		t.Fatalf("add with a failing save = %v, want the save error", err)
	}
	if got := s.SnapshotMCPServers(); len(got) != 1 || got[0].Name != "docs" {
		t.Fatalf("the registry after a failed add = %+v, want only docs", got)
	}
}

func TestUpdateMCPServerRollsBackWhenTheSaveFails(t *testing.T) {
	s, saving := stateWithFailingSave(t)
	*saving = false
	if _, err := s.UpdateMCPServer("docs", func(server *mcp.Record) { server.Status = mcp.StatusDisabled }); !errors.Is(err, errSave) {
		t.Fatalf("update with a failing save = %v, want the save error", err)
	}
	if got, _ := s.FindMCPServer("docs"); got.Status != mcp.StatusPending {
		t.Fatalf("the status after a failed update = %q, want %q", got.Status, mcp.StatusPending)
	}
}

func TestRemoveMCPServerKeepsTheServerWhenTheSaveFails(t *testing.T) {
	s, saving := stateWithFailingSave(t)
	*saving = false
	if _, err := s.RemoveMCPServer("docs"); !errors.Is(err, errSave) {
		t.Fatalf("remove with a failing save = %v, want the save error", err)
	}
	if _, ok := s.FindMCPServer("docs"); !ok {
		t.Fatal("a failed remove must keep the server in memory")
	}
}
