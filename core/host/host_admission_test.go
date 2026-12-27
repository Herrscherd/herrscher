package host

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/hostview"
)

func TestHostCheckRecordsAChangedKeyEvenWhenTheHostRefusesTheConnection(t *testing.T) {
	server := startTestSSHD(t)
	target := server.target(t)
	confirmed, pinned := pinFor(t, target)
	server.restartWithNewHostKey(t)
	layout := noMultiplexingLayout()
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	host := fleet.Host{Name: "build1", SSH: target, Workspace: "/srv/work", Bin: "/srv/bin/herrscher", HostKey: confirmed.Fingerprint, KnownHosts: pinned, Projects: []string{"app"}, MaxSessions: 1, WhenFull: fleet.FullWait}
	if err := st.AddHost(host); err != nil {
		t.Fatal(err)
	}
	reg := hostRegistryAt(t, st, layout)
	if _, err := runHostVerb(t, reg, "check", map[string]string{"name": "build1"}); err != nil {
		t.Fatalf("a check of a host that refuses its pin must report it, not fail: %v", err)
	}
	recorded, ok := st.FindHost("build1")
	if !ok {
		t.Fatal("the host vanished")
	}
	if recorded.KeyChanged == "" || recorded.KeyChanged == confirmed.Fingerprint {
		t.Fatalf("host check must record the key the server now presents, got %q", recorded.KeyChanged)
	}
	listed, err := runHostVerb(t, reg, "list", nil)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(listed, "key pinned") || !strings.Contains(listed, "key changed") {
		t.Fatalf("host list must show the host blocked, not pinned:\n%s", listed)
	}
	p := placerOver(st, hostview.NewPlacement(st, testHostDialer(layout), unknownVersion))
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if _, err := p.Ready(ctx, "build1"); !errors.Is(err, fleet.ErrKeyChanged) {
		t.Fatalf("under wait a changed key must be refused at once with fleet.ErrKeyChanged, not waited for, got %v", err)
	}
}

func TestHostTrustPinsThroughAStagedFile(t *testing.T) {
	server := startTestSSHD(t)
	target := server.target(t)
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddHost(fleet.Host{Name: "build1", SSH: target, Workspace: "/srv/work", Projects: []string{"app"}}); err != nil {
		t.Fatal(err)
	}
	reg := hostRegistryAt(t, st, noMultiplexingLayout())
	fingerprint := server.fingerprintOnDisk(t)
	if _, err := runHostVerb(t, reg, "trust", map[string]string{"name": "build1", "host-key": fingerprint}); err != nil {
		t.Fatalf("trust with the shown fingerprint: %v", err)
	}
	pinned, _ := st.FindHost("build1")
	if pinned.HostKey != fingerprint || pinned.KnownHosts == "" {
		t.Fatalf("trust must pin the record, got %+v", pinned)
	}
	data, err := os.ReadFile(pinned.KnownHosts)
	if err != nil {
		t.Fatalf("the pin file must be in place: %v", err)
	}
	onDisk, err := runner.ParseHostKey(strings.TrimSpace(string(data)))
	if err != nil || onDisk.Fingerprint != fingerprint {
		t.Fatalf("the pin file must hold the trusted key, got %q (%v)", data, err)
	}
	leftovers, err := filepath.Glob(pinned.KnownHosts + ".*.staging")
	if err != nil {
		t.Fatal(err)
	}
	if len(leftovers) != 0 {
		t.Fatalf("a committed pin leaves no staged file behind: %v", leftovers)
	}
}

var errStateWrite = errors.New("state write refused")

func TestHostTrustKeepsTheStateUnconfirmedWhenItsWriteFailsAfterThePin(t *testing.T) {
	server := startTestSSHD(t)
	target := server.target(t)
	var stateFails atomic.Bool
	st := state.NewStateWith(filepath.Join(t.TempDir(), "state.json"), func(name string, data []byte, perm os.FileMode) error {
		if stateFails.Load() {
			return errStateWrite
		}
		return os.WriteFile(name, data, perm)
	})
	if err := st.AddHost(fleet.Host{Name: "build1", SSH: target, Workspace: "/srv/work", Projects: []string{"app"}}); err != nil {
		t.Fatal(err)
	}
	knownHosts := st.KnownHostsFile("build1")
	if err := os.MkdirAll(filepath.Dir(knownHosts), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(knownHosts, []byte("first pin\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	stateFails.Store(true)
	reg := hostRegistryAt(t, st, noMultiplexingLayout())
	fingerprint := server.fingerprintOnDisk(t)
	_, err := runHostVerb(t, reg, "trust", map[string]string{"name": "build1", "host-key": fingerprint})
	if !errors.Is(err, errStateWrite) {
		t.Fatalf("a trust whose state cannot be saved must fail with the write error, got %v", err)
	}
	if host, ok := st.FindHost("build1"); !ok || host.HostKey != "" {
		t.Fatalf("a trust whose state write failed must leave the host unconfirmed, got %+v (found %v)", host, ok)
	}
	pinned, err := os.ReadFile(knownHosts)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(pinned), server.publicKeyBody(t)) {
		t.Fatalf("the pin written before the failed state write must be in known_hosts, got %q", pinned)
	}
}

func TestHostTrustSweepsStagedPinsLeftByACrash(t *testing.T) {
	server := startTestSSHD(t)
	target := server.target(t)
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddHost(fleet.Host{Name: "build1", SSH: target, Workspace: "/srv/work", Projects: []string{"app"}}); err != nil {
		t.Fatal(err)
	}
	knownHosts := st.KnownHostsFile("build1")
	if err := os.MkdirAll(filepath.Dir(knownHosts), 0o700); err != nil {
		t.Fatal(err)
	}
	orphan := stagingBeside(knownHosts, "111")
	fresh := stagingBeside(knownHosts, "222")
	for _, name := range []string{orphan, fresh} {
		if err := os.WriteFile(name, []byte("staged\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	past := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(orphan, past, past); err != nil {
		t.Fatal(err)
	}
	reg := hostRegistryAt(t, st, noMultiplexingLayout())
	fingerprint := server.fingerprintOnDisk(t)
	if _, err := runHostVerb(t, reg, "trust", map[string]string{"name": "build1", "host-key": fingerprint}); err != nil {
		t.Fatalf("trust with the shown fingerprint: %v", err)
	}
	if _, err := os.Stat(orphan); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a staged pin left by a crash must be swept by the next trust, stat: %v", err)
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Fatalf("a staged pin that may still belong to a running add must be kept, stat: %v", err)
	}
}

func TestHostTrustSweepsStagedPinsInAStateDirWithGlobCharacters(t *testing.T) {
	server := startTestSSHD(t)
	target := server.target(t)
	st := state.NewState(filepath.Join(t.TempDir(), "st[1]*?", "state.json"))
	if err := st.AddHost(fleet.Host{Name: "build1", SSH: target, Workspace: "/srv/work", Projects: []string{"app"}}); err != nil {
		t.Fatal(err)
	}
	knownHosts := st.KnownHostsFile("build1")
	if err := os.MkdirAll(filepath.Dir(knownHosts), 0o700); err != nil {
		t.Fatal(err)
	}
	orphan := stagingBeside(knownHosts, "333")
	if err := os.WriteFile(orphan, []byte("staged\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-2 * time.Hour)
	if err := os.Chtimes(orphan, past, past); err != nil {
		t.Fatal(err)
	}
	reg := hostRegistryAt(t, st, noMultiplexingLayout())
	fingerprint := server.fingerprintOnDisk(t)
	if _, err := runHostVerb(t, reg, "trust", map[string]string{"name": "build1", "host-key": fingerprint}); err != nil {
		t.Fatalf("trust with the shown fingerprint: %v", err)
	}
	if _, err := os.Stat(orphan); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a staged pin in a state directory with glob characters must still be swept, stat: %v", err)
	}
}

func stagingBeside(path, suffix string) string {
	return filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+"."+suffix)
}
