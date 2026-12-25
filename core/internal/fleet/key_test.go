package fleet_test

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/fleet"
)

func blockedHost() fleet.Host {
	host := sshHost()
	host.KeyChanged = otherKey
	return host
}

func TestTrustWithoutAKeyOnlyReadsTheOnePresented(t *testing.T) {
	store := newStore(t, blockedHost())
	shown, err := deskOn(store, line{scan: presenting(otherKey)}, withoutSource, wideRounds()).Trust(t.Context(), hostName, "")
	if err != nil {
		t.Fatal(err)
	}
	if shown.Pinned || shown.Key.Fingerprint != otherKey {
		t.Fatalf("shown %+v, want the presented key alone", shown)
	}
	if host := registered(t, store); host.HostKey != pinnedKey || host.KeyChanged != otherKey {
		t.Fatalf("reading a key changed the record: %+v", host)
	}
}

func TestTrustPinsTheConfirmedKeyAndUnblocksTheHost(t *testing.T) {
	store := newStore(t, blockedHost())
	shown, err := deskOn(store, line{scan: presenting(otherKey)}, withoutSource, wideRounds()).Trust(t.Context(), hostName, otherKey)
	if err != nil {
		t.Fatal(err)
	}
	host := registered(t, store)
	if !shown.Pinned || host.HostKey != otherKey || host.KeyChanged != "" || host.KnownHosts != store.KnownHostsFile(hostName) {
		t.Fatalf("pinned = %t on %+v, want the confirmed key", shown.Pinned, host)
	}
	if readPin(t, store) != pinnedLine {
		t.Fatalf("pin = %q, want the presented line", readPin(t, store))
	}
}

func TestTrustRefusesAKeyTheHostDoesNotPresent(t *testing.T) {
	for given, want := range map[string]error{"other": fleet.ErrKeyFormat, pinnedKey: fleet.ErrKeyMismatch} {
		store := newStore(t, blockedHost())
		_, err := deskOn(store, line{scan: presenting(otherKey)}, withoutSource, wideRounds()).Trust(t.Context(), hostName, given)
		if !errors.Is(err, want) {
			t.Fatalf("trusting %q answered %v, want %v", given, err, want)
		}
		requireNoPin(t, store)
		if host := registered(t, store); host.KeyChanged != otherKey {
			t.Fatalf("a refused key unblocked the host: %+v", host)
		}
	}
}
