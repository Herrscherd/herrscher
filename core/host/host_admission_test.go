package host

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func hostRegistryAt(t *testing.T, st *state.State, layout RuntimeLayout) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountHostFamily(reg, hostFamily{messages: newHostMessages(), cliMessages: clitext.NewMessages(), lang: testLanguage(), warn: io.Discard, store: st, layout: layout}); err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestHostCheckRecordsAChangedKeyEvenWhenTheHostRefusesTheConnection(t *testing.T) {
	server := startTestSSHD(t)
	target := server.target(t)
	confirmed, pinned := pinFor(t, target)
	server.restartWithNewHostKey(t)
	layout := noMultiplexingLayout()
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	host := state.Host{Name: "build1", SSH: target, Workspace: "/srv/work", Bin: "/srv/bin/herrscher", HostKey: confirmed.Fingerprint, KnownHosts: pinned, Projects: []string{"app"}, MaxSessions: 1, WhenFull: state.FullWait}
	if err := st.AddHost(host); err != nil {
		t.Fatal(err)
	}
	reg := hostRegistryAt(t, st, layout)
	if _, err := runHostVerb(t, reg, "check", map[string]string{paramName: "build1"}); err != nil {
		t.Fatalf("a check of a host that refuses its pin must report it, not fail: %v", err)
	}
	recorded, ok := st.FindHost("build1")
	if !ok {
		t.Fatal("the host vanished")
	}
	if recorded.KeyChanged == "" || recorded.KeyChanged == confirmed.Fingerprint {
		t.Fatalf("host check must record the key the server now presents, got %q", recorded.KeyChanged)
	}
	listed, err := snapshotHostListing(st).RenderText(clitext.NewMessages(), testLanguage()())
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(listed, "key pinned") || !strings.Contains(listed, "key changed") {
		t.Fatalf("host list must show the host blocked, not pinned:\n%s", listed)
	}
	p := newHostPlacer(newHostMessages(), clitext.NewMessages(), testLanguage(), io.Discard, st, layout, "inst", nil, func() string { return "" }, agent.Workspaces{})
	p.waitLimit, p.pollInterval = time.Hour, time.Hour
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	if _, err := p.Ready(ctx, "build1"); !errors.Is(err, errHostKeyChanged) {
		t.Fatalf("under wait a changed key must be refused at once with errHostKeyChanged, not waited for, got %v", err)
	}
}

func TestHostTrustPinsThroughAStagedFile(t *testing.T) {
	server := startTestSSHD(t)
	target := server.target(t)
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddHost(state.Host{Name: "build1", SSH: target, Workspace: "/srv/work", Projects: []string{"app"}}); err != nil {
		t.Fatal(err)
	}
	reg := hostRegistryAt(t, st, noMultiplexingLayout())
	fingerprint := server.fingerprintOnDisk(t)
	if _, err := runHostVerb(t, reg, "trust", map[string]string{paramName: "build1", paramHostKey: fingerprint}); err != nil {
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

func TestCommitHostLeavesTheRegisteredHostsPinAlone(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddHost(state.Host{AllProjects: true, Name: "build1", SSH: "me@first", Workspace: "/srv/work"}); err != nil {
		t.Fatal(err)
	}
	final := st.KnownHostsFile("build1")
	if err := os.MkdirAll(filepath.Dir(final), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(final, []byte("first pin\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	staged, err := runner.StagePinHostKey(final, runner.HostKey{Line: "build1 ssh-ed25519 AAAA", Fingerprint: "SHA256:second"})
	if err != nil {
		t.Fatal(err)
	}
	err = commitHost(st, state.Host{AllProjects: true, Name: "build1", SSH: "me@second", Workspace: "/srv/work", KnownHosts: final}, staged)
	if !errors.Is(err, state.ErrHostExists) {
		t.Fatalf("a second add of a taken name must be refused, got %v", err)
	}
	data, readErr := os.ReadFile(final)
	if readErr != nil || string(data) != "first pin\n" {
		t.Fatalf("the registered host's pin must survive a refused add, got %q (%v)", data, readErr)
	}
	if _, statErr := os.Stat(staged.Path()); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("the refused add must remove its own staged pin, stat: %v", statErr)
	}
	if kept, _ := st.FindHost("build1"); kept.SSH != "me@first" {
		t.Fatalf("the refused add must not touch the record, got %+v", kept)
	}
}

func TestEnsureProjectRefusesASessionWithNoProjectOnAListedHost(t *testing.T) {
	listed := state.Host{Name: "build1", SSH: "me@build1", Workspace: "/srv/work", Bin: "/srv/bin/herrscher", Projects: []string{"app"}}
	p := placerWith(t, listed, "")
	if err := p.EnsureProject(t.Context(), "build1", "", "/srv/work/repo"); !errors.Is(err, errProjectMissing) {
		t.Fatalf("a session with no project on a host with a list must be refused, got %v", err)
	}
	if err := p.CheckProject("build1", ""); !errors.Is(err, errProjectMissing) {
		t.Fatalf("the admission check must refuse it too, got %v", err)
	}
	open := state.Host{Name: "build1", SSH: "me@build1", Workspace: "/srv/work", Bin: "/srv/bin/herrscher", AllProjects: true}
	if err := placerWith(t, open, "").EnsureProject(t.Context(), "build1", "", "/srv/work/repo"); err != nil {
		t.Fatalf("a host that allows every project takes a session with none, got %v", err)
	}
}

func TestCheckProjectRefusesBeforeAnyPlaceIsTaken(t *testing.T) {
	p := placerWith(t, state.Host{Name: "build1", SSH: "me@build1", Workspace: "/srv/work", Projects: []string{"app"}}, "")
	if err := p.CheckProject("build1", "secret"); !errors.Is(err, errProjectNotAllowed) {
		t.Fatalf("a project off the list must be refused without contacting the host, got %v", err)
	}
	if err := p.CheckProject("build1", "app"); err != nil {
		t.Fatalf("a listed project must pass, got %v", err)
	}
}

func TestWaitAdmissionEndsAtTheWaitLimitWhenTheBinaryCheckHangs(t *testing.T) {
	p := placerWith(t, state.Host{AllProjects: true, Name: "build1", SSH: "me@build1", Workspace: "/srv/work", Bin: "/srv/bin/herrscher", MaxSessions: 1, WhenFull: state.FullWait}, "")
	p.waitLimit, p.pollInterval = 30*time.Millisecond, time.Hour
	p.binaryVerifier = func(ctx context.Context, _ runner.SSH, _, _ string) error {
		<-ctx.Done()
		return ctx.Err()
	}
	answered := make(chan error, 1)
	go func() {
		_, err := p.awaitRoom(t.Context(), "build1")
		answered <- err
	}()
	select {
	case err := <-answered:
		if !errors.Is(err, errHostWaitLimit) {
			t.Fatalf("a binary check that hangs must end the wait at its limit, got %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the wait for a room outlived its limit while the binary check hung")
	}
}

func TestWaitingEndsWithTheLastRealAttempt(t *testing.T) {
	if err := withLastAttempt(errHostWaitLimit, nil); !errors.Is(err, errHostWaitLimit) || errors.Is(err, errHostFull) {
		t.Fatalf("a wait that never tried a room must name only the limit, got %v", err)
	}
	last := errHostUnreachable
	if err := withLastAttempt(errHostWaitLimit, last); !errors.Is(err, errHostWaitLimit) || !errors.Is(err, errHostUnreachable) {
		t.Fatalf("the last real attempt must be kept, got %v", err)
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
	if err := st.AddHost(state.Host{Name: "build1", SSH: target, Workspace: "/srv/work", Projects: []string{"app"}}); err != nil {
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
	_, err := runHostVerb(t, reg, "trust", map[string]string{paramName: "build1", paramHostKey: fingerprint})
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
	if err := st.AddHost(state.Host{Name: "build1", SSH: target, Workspace: "/srv/work", Projects: []string{"app"}}); err != nil {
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
	if _, err := runHostVerb(t, reg, "trust", map[string]string{paramName: "build1", paramHostKey: fingerprint}); err != nil {
		t.Fatalf("trust with the shown fingerprint: %v", err)
	}
	if _, err := os.Stat(orphan); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a staged pin left by a crash must be swept by the next trust, stat: %v", err)
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Fatalf("a staged pin that may still belong to a running add must be kept, stat: %v", err)
	}
}

func TestAwaitRoomEndsWithoutAFullErrorWhenItNeverReachedTheFront(t *testing.T) {
	p := placerWith(t, state.Host{AllProjects: true, Name: "build1", SSH: "me@build1", Workspace: "/srv/work", Bin: "/srv/bin/herrscher", MaxSessions: 1, WhenFull: state.FullWait}, "")
	p.waitLimit, p.pollInterval = time.Hour, time.Hour
	p.queue.join("build1")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	_, err := p.awaitRoom(ctx, "build1")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("a wait cancelled before its turn must end with the cancellation, got %v", err)
	}
	if errors.Is(err, errHostFull) {
		t.Fatalf("a wait that never tried a room must not report the host as full, got %v", err)
	}
}

func TestHostTrustSweepsStagedPinsInAStateDirWithGlobCharacters(t *testing.T) {
	server := startTestSSHD(t)
	target := server.target(t)
	st := state.NewState(filepath.Join(t.TempDir(), "st[1]*?", "state.json"))
	if err := st.AddHost(state.Host{Name: "build1", SSH: target, Workspace: "/srv/work", Projects: []string{"app"}}); err != nil {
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
	if _, err := runHostVerb(t, reg, "trust", map[string]string{paramName: "build1", paramHostKey: fingerprint}); err != nil {
		t.Fatalf("trust with the shown fingerprint: %v", err)
	}
	if _, err := os.Stat(orphan); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a staged pin in a state directory with glob characters must still be swept, stat: %v", err)
	}
}

func stagingBeside(path, suffix string) string {
	return filepath.Join(filepath.Dir(path), "."+filepath.Base(path)+"."+suffix)
}

func TestCommitHostRemovesTheHostWhenItsPinCannotBeCommitted(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	final := st.KnownHostsFile("build1")
	staged, err := runner.StagePinHostKey(final, runner.HostKey{Line: "build1 ssh-ed25519 AAAA", Fingerprint: "SHA256:second"})
	if err != nil {
		t.Fatal(err)
	}
	if removeErr := os.RemoveAll(filepath.Dir(final)); removeErr != nil {
		t.Fatal(removeErr)
	}
	err = commitHost(st, state.Host{AllProjects: true, Name: "build1", SSH: "me@second", Workspace: "/srv/work", KnownHosts: final}, staged)
	if err == nil {
		t.Fatal("a pin that cannot be committed must fail the add")
	}
	if _, ok := st.FindHost("build1"); ok {
		t.Fatal("the host must leave the store when its pin is not committed")
	}
}
