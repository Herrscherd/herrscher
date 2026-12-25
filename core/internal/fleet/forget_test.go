package fleet_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func pinnedHostIn(t *testing.T, store *state.State) {
	t.Helper()
	knownHosts := store.KnownHostsFile(hostName)
	if err := runner.PinHostKey(knownHosts, runner.HostKey{Line: pinnedLine}); err != nil {
		t.Fatal(err)
	}
	host := sshHost()
	host.KnownHosts = knownHosts
	if err := store.AddHost(host); err != nil {
		t.Fatal(err)
	}
}

func TestForgetDropsTheHostAndItsPin(t *testing.T) {
	store := newStore(t)
	pinnedHostIn(t, store)
	if err := deskOn(store, line{}, withoutSource, wideRounds()).Forget(hostName); err != nil {
		t.Fatal(err)
	}
	requireNothingKept(t, store)
}

func TestForgetKeepsThePinWhenTheRecordCannotBeSaved(t *testing.T) {
	full := errors.New("no space left on device")
	var fails atomic.Bool
	store := state.NewStateWith(filepath.Join(t.TempDir(), "state.json"), func(name string, data []byte, perm os.FileMode) error {
		if fails.Load() {
			return full
		}
		return os.WriteFile(name, data, perm)
	})
	pinnedHostIn(t, store)
	fails.Store(true)
	if err := deskOn(store, line{}, withoutSource, wideRounds()).Forget(hostName); !errors.Is(err, full) {
		t.Fatalf("forget answered %v, want the write that failed", err)
	}
	if readPin(t, store) != pinnedLine {
		t.Fatal("a host that could not be forgotten must keep its pin")
	}
}

func TestForgetRefusesAHostThatCarriesSessions(t *testing.T) {
	store := newStore(t, provisionedHost())
	if err := store.AddSessionInSlot(state.Session{Name: "run-a", Host: hostName}, nil); err != nil {
		t.Fatal(err)
	}
	err := deskOn(store, line{}, withoutSource, wideRounds()).Forget(hostName)
	if carrying, ok := errors.AsType[*fleet.CarriesError](err); !ok || !slices.Equal(carrying.Sessions, []string{"run-a"}) {
		t.Fatalf("forget answered %v, want the session it carries named", err)
	}
	if _, found := store.FindHost(hostName); !found {
		t.Fatal("a host that carries a session must stay registered")
	}
}
