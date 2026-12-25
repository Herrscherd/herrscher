package state

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/fleet"
)

func TestHostsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	s := NewState(path)
	h := fleet.Host{Name: "build1", SSH: "me@build1", Workspace: "/srv/work", Bin: "/home/me/.herrscher/bin/herrscher", Version: "abc1234", GOOS: "linux", GOARCH: "arm64"}
	if err := s.AddHost(h); err != nil {
		t.Fatal(err)
	}
	back, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := back.FindHost("build1")
	if !ok {
		t.Fatal("host did not survive the round trip")
	}
	if got.Name != h.Name || got.SSH != h.SSH || got.Workspace != h.Workspace || got.Bin != h.Bin || got.Version != h.Version || got.GOOS != h.GOOS || got.GOARCH != h.GOARCH {
		t.Fatalf("host = %+v, want %+v", got, h)
	}
}

func TestAddHostRefusesANameAlreadyTaken(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := s.AddHost(fleet.Host{Name: "build1", SSH: "me@old"}); err != nil {
		t.Fatal(err)
	}
	if err := s.AddHost(fleet.Host{Name: "build1", SSH: "me@new"}); !errors.Is(err, fleet.ErrExists) {
		t.Fatalf("a second add of the name must be refused, got %v", err)
	}
	if got := s.SnapshotHosts(); len(got) != 1 || got[0].SSH != "me@old" {
		t.Fatalf("the registered host must stay as it was, got %+v", got)
	}
}

func TestRemoveHostReportsWhetherItWasThere(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := s.AddHost(fleet.Host{Name: "build1"}); err != nil {
		t.Fatal(err)
	}
	found, err := s.RemoveHost("build1")
	if err != nil || !found {
		t.Fatalf("found=%v err=%v", found, err)
	}
	found, err = s.RemoveHost("build1")
	if err != nil || found {
		t.Fatalf("second remove: found=%v err=%v", found, err)
	}
}

func TestLocalIsNeverAStoredHost(t *testing.T) {
	s := NewState(filepath.Join(t.TempDir(), "state.json"))
	if _, ok := s.FindHost(fleet.Local); ok {
		t.Fatal("local must not be a stored record")
	}
}

func TestSessionHostDefaultsToEmpty(t *testing.T) {
	if (Session{Name: "s"}).Host != "" {
		t.Fatal("a session must be local until it says otherwise")
	}
}
