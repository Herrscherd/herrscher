package fleet_test

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	hostName       = "build1"
	hostTarget     = "me@build1"
	hostWorkspace  = "/srv/work"
	hostBin        = "/hs"
	pinnedKey      = "SHA256:pinned"
	pinnedLine     = "build1 ssh-ed25519 AAAA"
	otherKey       = "SHA256:other"
	hostHome       = "/home/me"
	installedBin   = "/home/me/.herrscher/bin/herrscher"
	sourceRevision = "abc1234"
	stallSeconds   = "60"
	stallRound     = 50 * time.Millisecond
	wideRound      = 20 * time.Second
	copyStep       = "copy"
	reachStep      = "true"
	fullResources  = "cpus 4\nmemory_kb 8388608\nmemory_available_kb 4194304\n"
	loadLine       = "1.50 0.00 0.00 1/100 1\n"
)

type scripted func(ctx context.Context, argv []string) *exec.Cmd

func (s scripted) Command(ctx context.Context, _ string, argv ...string) *exec.Cmd {
	return s(ctx, argv)
}

func (s scripted) Copy(ctx context.Context, source, destination string) *exec.Cmd {
	return s(ctx, []string{copyStep, source, destination})
}

func (scripted) Describe() string { return "fake" }

func succeeds(ctx context.Context) *exec.Cmd { return exec.CommandContext(ctx, "true") }

func refuses(ctx context.Context) *exec.Cmd { return exec.CommandContext(ctx, "false") }

func stalls(ctx context.Context) *exec.Cmd { return exec.CommandContext(ctx, "sleep", stallSeconds) }

func prints(ctx context.Context, text string) *exec.Cmd {
	return exec.CommandContext(ctx, "printf", "%s", text)
}

func answering(ctx context.Context, _ []string) *exec.Cmd { return succeeds(ctx) }

func onSteps(answer func(context.Context) *exec.Cmd, steps ...string) scripted {
	return func(ctx context.Context, argv []string) *exec.Cmd {
		if slices.Contains(steps, argv[0]) {
			return answer(ctx)
		}
		return succeeds(ctx)
	}
}

func measuring(resources string) scripted {
	return func(ctx context.Context, argv []string) *exec.Cmd {
		switch {
		case slices.Equal(argv, runner.ResourcesArgv()):
			return prints(ctx, resources)
		case slices.Equal(argv, runner.LoadArgv()):
			return prints(ctx, loadLine)
		}
		return succeeds(ctx)
	}
}

type machine struct {
	mu    sync.Mutex
	steps [][]string
	reply func(ctx context.Context, argv []string) *exec.Cmd
}

func (m *machine) run(ctx context.Context, argv []string) *exec.Cmd {
	m.mu.Lock()
	m.steps = append(m.steps, slices.Clone(argv))
	m.mu.Unlock()
	return m.reply(ctx, argv)
}

func (m *machine) asked(step string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.ContainsFunc(m.steps, func(argv []string) bool { return argv[0] == step })
}

func installable(uname string) func(ctx context.Context, argv []string) *exec.Cmd {
	return func(ctx context.Context, argv []string) *exec.Cmd {
		switch argv[0] {
		case "uname":
			return prints(ctx, uname)
		case "pwd":
			return prints(ctx, hostHome+"\n")
		case "sh":
			return prints(ctx, builtDigest+"  herrscher\n")
		}
		return succeeds(ctx)
	}
}

const (
	builtContent = "herrscher"
	builtDigest  = "ba1309a50a9518aae6ae4fea4c6849bdf595ade586a2611fb51e1a50fd582534"
	otherDigest  = "0000000000000000000000000000000000000000000000000000000000000000"
)

type checkout struct{}

func (checkout) Build(_ context.Context, path, _, _ string) error {
	return os.WriteFile(path, []byte(builtContent), 0o600)
}

func (checkout) Version(context.Context) string { return sourceRevision }

func withSource() (fleet.Source, bool) { return checkout{}, true }

func withoutSource() (fleet.Source, bool) { return nil, false }

type line struct {
	run  fleet.Runner
	scan func(ctx context.Context) (runner.HostKey, error)
}

func (l line) Open(fleet.Host) (fleet.Runner, error) { return l.run, nil }

func (l line) ScanKey(ctx context.Context, _ string) (runner.HostKey, error) { return l.scan(ctx) }

func presenting(fingerprint string) func(context.Context) (runner.HostKey, error) {
	return func(context.Context) (runner.HostKey, error) {
		return runner.HostKey{Type: "ssh-ed25519", Line: pinnedLine, Fingerprint: fingerprint}, nil
	}
}

func scanRefused(cause error) func(context.Context) (runner.HostKey, error) {
	return func(context.Context) (runner.HostKey, error) { return runner.HostKey{}, cause }
}

func scanStalled(ctx context.Context) (runner.HostKey, error) {
	<-ctx.Done()
	return runner.HostKey{}, ctx.Err()
}

func newStore(t *testing.T, hosts ...fleet.Host) *state.State {
	t.Helper()
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	for index := range hosts {
		if err := store.AddHost(hosts[index]); err != nil {
			t.Fatal(err)
		}
	}
	return store
}

func deskOn(store fleet.Store, connect fleet.Connector, source func() (fleet.Source, bool), rounds fleet.Rounds) *fleet.Desk {
	return fleet.NewDesk(fleet.Needs{Hosts: store, Connect: connect, Source: source, Now: time.Now, Rounds: rounds})
}

func wideRounds() fleet.Rounds {
	return fleet.Rounds{Version: wideRound, Reach: wideRound, Probe: wideRound}
}

func registered(t *testing.T, store fleet.Store) fleet.Host {
	t.Helper()
	host, ok := store.FindHost(hostName)
	if !ok {
		t.Fatalf("%s is not registered", hostName)
	}
	return host
}

func readPin(t *testing.T, store fleet.Store) string {
	t.Helper()
	pin, err := os.ReadFile(store.KnownHostsFile(hostName))
	if errors.Is(err, os.ErrNotExist) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(pin))
}
