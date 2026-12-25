package state

import (
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

func TestUpdateHostAtAppliesOnlyWhileTheHostIsTheOneRead(t *testing.T) {
	cases := []struct {
		name    string
		remove  bool
		readd   bool
		wantErr error
	}{
		{name: "unchanged host applies"},
		{name: "removed host refuses", remove: true, wantErr: fleet.ErrReplaced},
		{name: "removed and added back refuses", remove: true, readd: true, wantErr: fleet.ErrReplaced},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			checkUpdateHostAt(t, tc.remove, tc.readd, tc.wantErr)
		})
	}
}

func checkUpdateHostAt(t *testing.T, remove, readd bool, wantErr error) {
	t.Helper()
	st := NewState(filepath.Join(t.TempDir(), "s.json"))
	requireNoError(t, st.AddHost(fleet.Host{Name: "build1"}))
	generation := st.HostGeneration("build1")
	replaceBuild1(t, st, remove, readd)
	applied := false
	_, err := st.UpdateHostAt("build1", generation, func(host *fleet.Host) error {
		applied = true
		host.Cores = 4
		return nil
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("UpdateHostAt answered %v, want %v", err, wantErr)
	}
	if applied != (wantErr == nil) {
		t.Fatalf("change applied = %v, want %v", applied, wantErr == nil)
	}
}

func replaceBuild1(t *testing.T, st *State, remove, readd bool) {
	t.Helper()
	if remove {
		_, err := st.RemoveHost("build1")
		requireNoError(t, err)
	}
	if readd {
		requireNoError(t, st.AddHost(fleet.Host{Name: "build1"}))
	}
}

func requireNoError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestHostGenerationIsTheTokenOfThePresentIncarnation(t *testing.T) {
	st := NewState(filepath.Join(t.TempDir(), "s.json"))
	requireNoError(t, st.AddHost(fleet.Host{Name: "build1"}))
	first := st.HostGeneration("build1")
	if first == 0 {
		t.Fatal("a registered host carries the absent sentinel 0 as its generation")
	}
	_, err := st.UpdateHost("build1", func(*fleet.Host) error { return nil })
	requireNoError(t, err)
	if got := st.HostGeneration("build1"); got != first {
		t.Fatalf("generation after an update = %d, want %d", got, first)
	}
	_, err = st.RemoveHost("build1")
	requireNoError(t, err)
	if got := st.HostGeneration("build1"); got != 0 {
		t.Fatalf("generation after removal = %d, want the absent sentinel 0", got)
	}
	requireNoError(t, st.AddHost(fleet.Host{Name: "build1"}))
	if got := st.HostGeneration("build1"); got == first || got == 0 {
		t.Fatalf("generation of the re-added host = %d, want a token distinct from %d and from 0", got, first)
	}
}

func TestUpdateHostAtRefusesEveryStaleGenerationAfterPurge(t *testing.T) {
	st := NewState(filepath.Join(t.TempDir(), "s.json"))
	absent := st.HostGeneration("build1")
	requireNoError(t, st.AddHost(fleet.Host{Name: "build1"}))
	read := st.HostGeneration("build1")
	_, err := st.RemoveHost("build1")
	requireNoError(t, err)
	requireNoError(t, st.AddHost(fleet.Host{Name: "build1"}))
	current := st.HostGeneration("build1")
	for _, stale := range []uint64{absent, read} {
		applied := false
		_, staleErr := st.UpdateHostAt("build1", stale, func(*fleet.Host) error {
			applied = true
			return nil
		})
		if !errors.Is(staleErr, fleet.ErrReplaced) || applied {
			t.Fatalf("UpdateHostAt with stale generation %d answered %v (applied %v), want ErrHostReplaced", stale, staleErr, applied)
		}
	}
	_, err = st.UpdateHostAt("build1", current, func(*fleet.Host) error { return nil })
	requireNoError(t, err)
}

func TestHostGenerationsHoldOnlyRegisteredHosts(t *testing.T) {
	st := NewState(filepath.Join(t.TempDir(), "s.json"))
	for idx := range 500 {
		name := fmt.Sprintf("probe%d", idx)
		requireNoError(t, st.AddHost(fleet.Host{Name: name}))
		_, err := st.RemoveHost(name)
		requireNoError(t, err)
	}
	if got := len(st.HostGenerations()); got != 0 {
		t.Fatalf("generations after 500 add and remove cycles = %d entries, want 0", got)
	}
	requireNoError(t, st.AddHost(fleet.Host{Name: "build1"}))
	requireNoError(t, st.AddHost(fleet.Host{Name: "build2"}))
	if got := len(st.HostGenerations()); got != 2 {
		t.Fatalf("generations of two registered hosts = %d entries, want 2", got)
	}
}

func TestLoadedHostsKeepTheirGeneration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.json")
	requireNoError(t, NewState(path).AddHost(fleet.Host{Name: "build1"}))
	loaded, err := LoadState(path)
	requireNoError(t, err)
	generation := loaded.HostGeneration("build1")
	if generation == 0 {
		t.Fatal("a host read from disk carries the absent sentinel 0 as its generation")
	}
	_, err = loaded.UpdateHostAt("build1", generation, func(host *fleet.Host) error {
		host.Cores = 2
		return nil
	})
	requireNoError(t, err)
}

func TestAddHostRollbackForgetsItsGeneration(t *testing.T) {
	st := NewState(filepath.Join(t.TempDir(), "s.json"))
	st.write = failEveryWrite
	if err := st.AddHost(fleet.Host{Name: "build1"}); !errors.Is(err, errInjectedSave) {
		t.Fatalf("AddHost error = %v, want the save failure", err)
	}
	if got := st.HostGeneration("build1"); got != 0 {
		t.Fatalf("generation after a failed AddHost = %d, want the absent sentinel 0", got)
	}
	if got := len(st.HostGenerations()); got != 0 {
		t.Fatalf("generations after a failed AddHost = %d entries, want 0", got)
	}
}

func TestRemoveHostRollbackRestoresItsGeneration(t *testing.T) {
	st := NewState(filepath.Join(t.TempDir(), "s.json"))
	requireNoError(t, st.AddHost(fleet.Host{Name: "build1"}))
	generation := st.HostGeneration("build1")
	st.write = failEveryWrite
	if _, err := st.RemoveHost("build1"); !errors.Is(err, errInjectedSave) {
		t.Fatalf("RemoveHost error = %v, want the save failure", err)
	}
	if _, present := st.FindHost("build1"); !present {
		t.Fatal("host gone after a failed RemoveHost")
	}
	if got := st.HostGeneration("build1"); got != generation {
		t.Fatalf("generation after a failed RemoveHost = %d, want %d", got, generation)
	}
	st.write = atomicfile.Write
	_, err := st.UpdateHostAt("build1", generation, func(*fleet.Host) error { return nil })
	requireNoError(t, err)
}
