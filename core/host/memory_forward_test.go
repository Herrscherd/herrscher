//go:build unix

package host

import (
	"context"
	"errors"
	"io"
	"net"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/instance"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/daemontest"
	"github.com/Herrscherd/herrscher/core/memorylink"
	"github.com/Herrscherd/herrscher/core/plugincmd"
)

const sharedProjectKey = "projects/shop/api"

func sharedProjectVault() *fakeMemory {
	return &fakeMemory{nodes: map[string]memory.Node{
		sharedProjectKey: {Key: sharedProjectKey, Kind: memory.KindProject, Title: "api"},
	}}
}

func memoryCommandRegistry(t *testing.T, st *state.State, source memorylink.Source) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountMemoryFamily(reg, clitext.NewMessages(), fixedLanguage(i18n.English), st, source); err != nil {
		t.Fatal(err)
	}
	skills, err := skillFamily(clitext.NewMessages(), fixedLanguage(i18n.English), skillTestStore(t), source)
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.MountNative(skills); err != nil {
		t.Fatal(err)
	}
	memoryFamily := command.Family(mustName(t, "memory"), contracts.RoleOperator,
		command.Leaf(mustName(t, "probe"), contracts.EffectRead, noopRun).Access(contracts.ResourceConnection))
	mountPlugins(t, reg, plugincmd.Needs{Plugins: []plugin.Plugin{memoryPluginOf(memoryFamily)}, Lend: memorylink.Lend(source)})
	return reg
}

func TestTheCommandsThatBorrowTheMemoryRunInTheDaemon(t *testing.T) {
	opened := registerLocalMemoryTrap(t)
	reg := memoryCommandRegistry(t, nil, memorylink.NewLocal(clitext.NewMessages()))
	var forwarded [][]string
	forwardDaemonOwnedCommands(reg, testRuntime(t), "inst", func(_ context.Context, _ string, argv []string) (string, bool, error) {
		forwarded = append(forwarded, argv)
		return "from the daemon", true, nil
	}, false)
	for _, argv := range [][]string{
		{"memory", "locate", "--key", "k"},
		{"memory", "forget", "--key", "k"},
		{"memory", "record", "--key", "k", "--kind", "fact"},
		{"memory", "list"},
		{"memory", "search", "--text=--x"},
		{"memory", "unlink", "--from", "a", "--to", "b"},
		{"memory", "probe"},
		{"skill", "list"},
		{"skill", "promote", "--owner", "me", "s"},
	} {
		forwarded = nil
		out, err := dispatchText(WithLocalOperator(t.Context()), reg, argv)
		if err != nil || out != "from the daemon" {
			t.Errorf("%v answered (%q, %v), want the answer of the daemon", argv, out, err)
		}
		if len(forwarded) != 1 || !slices.Equal(forwarded[0], argv) {
			t.Errorf("%v reached the daemon as %v, want it unchanged", argv, forwarded)
		}
	}
	if n := opened.Load(); n != 0 {
		t.Errorf("the command opened its own memory %d time(s) while a daemon answered, want 0", n)
	}
}

func TestAMemoryCommandCutInTheDaemonIsNotRunAgainInItsProcess(t *testing.T) {
	opened := registerLocalMemoryTrap(t)
	socket := testSocketPath(t, "cut.sock")
	var received atomic.Int32
	daemontest.Handle(t, socket, func(conn net.Conn) {
		if _, err := conn.Read(make([]byte, 1)); err == nil {
			received.Add(1)
		}
	})
	t.Setenv(envx.CommandSocketVar, socket)
	layout := testRuntime(t)
	reg := memoryCommandRegistry(t, nil, memorylink.NewLocal(clitext.NewMessages()))
	forwardDaemonOwnedCommands(reg, layout, "inst", forwarderFor(layout), true)
	argv := []string{"memory", "forget", "--key", sharedProjectKey}
	if out, err := dispatchText(WithLocalOperator(t.Context()), reg, argv); err == nil {
		t.Errorf("the cut command answered %q, want its failure", out)
	}
	if got := received.Load(); got != 1 {
		t.Errorf("the daemon received the command %d time(s), want 1", got)
	}
	if n := opened.Load(); n != 0 {
		t.Errorf("the command opened its own memory %d time(s) after the cut, want 0", n)
	}
}

func TestASkillCommandThatNeedsNoMemoryStaysInItsProcess(t *testing.T) {
	registerLocalMemoryTrap(t)
	reg := memoryCommandRegistry(t, nil, memorylink.NewLocal(clitext.NewMessages()))
	forwardDaemonOwnedCommands(reg, testRuntime(t), "inst", func(_ context.Context, _ string, argv []string) (string, bool, error) {
		t.Errorf("%v was handed to the daemon", argv)
		return "", true, nil
	}, false)
	if _, err := dispatchText(WithLocalOperator(t.Context()), reg, []string{"skill", "show", "--name", "absent"}); err == nil {
		t.Error("an absent skill was shown")
	}
}

func relayedSocket(t *testing.T, target string) string {
	t.Helper()
	path := testSocketPath(t, "relay.sock")
	daemontest.Handle(t, path, func(near net.Conn) {
		far, err := (&net.Dialer{}).DialContext(t.Context(), "unix", target)
		if err != nil {
			t.Errorf("dial the session socket: %v", err)
			return
		}
		go func() {
			_, copyErr := io.Copy(far, near)
			closeErr := far.Close()
			if copyErr != nil && !errors.Is(copyErr, net.ErrClosed) {
				t.Logf("relay the request: %v, close: %v", copyErr, closeErr)
			}
		}()
		if _, err := io.Copy(near, far); err != nil && !errors.Is(err, net.ErrClosed) {
			t.Logf("relay the answer: %v", err)
		}
	})
	return path
}

func runInsideSession(t *testing.T, socket string, argv []string) (string, error) {
	t.Helper()
	t.Setenv(envx.CommandSocketVar, socket)
	layout := isolatedRuntimeDir(t)
	reg := memoryCommandRegistry(t, nil, memorylink.Refuse(&daemonlink.NotRunningError{Socket: daemonlink.NamedSocket()}))
	forwardDaemonOwnedCommands(reg, layout, "inst", forwarderFor(layout), false)
	return dispatchText(WithLocalOperator(t.Context()), reg, argv)
}

func servedSession(t *testing.T, h *hub, name string) string {
	t.Helper()
	path := testSocketPath(t, name+".sock")
	daemontest.ServeWith(t, isolatedRuntimeDir(t), path, h.sessionServer(name))
	return path
}

func eachWayToASession(t *testing.T, h *hub, name string, check func(t *testing.T, socket string)) {
	t.Helper()
	local := servedSession(t, h, name)
	t.Run(name+" on this machine", func(t *testing.T) { check(t, local) })
	t.Run(name+" through an ssh relay", func(t *testing.T) { check(t, relayedSocket(t, local)) })
}

func projectHub(t *testing.T, st *state.State, source memorylink.Source) *hub {
	t.Helper()
	return authzHubOver(t, st, memoryCommandRegistry(t, st, source), func(needs *hubNeeds) {
		needs.languages.fallback = fixedLanguageSource(i18n.English)
	})
}

func TestAMemberSessionReadsTheMemoryOfTheDaemon(t *testing.T) {
	opened := registerLocalMemoryTrap(t)
	h := projectHub(t, governedProjectWithStrayViewer(t), heldMemory{sharedProjectVault()})
	eachWayToASession(t, h, "lead", func(t *testing.T, socket string) {
		t.Helper()
		out, err := runInsideSession(t, socket, []string{"memory", "search", "--text", "api"})
		if err != nil || !strings.Contains(out, sharedProjectKey) {
			t.Fatalf("search answered (%q, %v), want what the memory of the daemon holds", out, err)
		}
	})
	if n := opened.Load(); n != 0 {
		t.Errorf("a local memory was opened %d time(s), want 0", n)
	}
}

func TestAStraySessionIsRefusedTheMemoryOfTheDaemon(t *testing.T) {
	registerLocalMemoryTrap(t)
	h := projectHub(t, governedProjectWithStrayViewer(t), heldMemory{sharedProjectVault()})
	refusal := cli.Localize(clitext.NewMessages(), projects.ErrSessionRole, i18n.English).Error()
	eachWayToASession(t, h, "stray", func(t *testing.T, socket string) {
		t.Helper()
		out, err := runInsideSession(t, socket, []string{"memory", "search", "--text", "api"})
		if err == nil || !strings.Contains(err.Error(), refusal) {
			t.Fatalf("search answered (%q, %v), want the refusal %q", out, err, refusal)
		}
	})
}

func TestAnAgentSessionMayNotDeleteFromTheMemoryOfTheDaemon(t *testing.T) {
	registerLocalMemoryTrap(t)
	vault := sharedProjectVault()
	h := projectHub(t, governedProjectWithStrayViewer(t), heldMemory{vault})
	eachWayToASession(t, h, "lead", func(t *testing.T, socket string) {
		t.Helper()
		out, err := runInsideSession(t, socket, []string{"memory", "forget", "--key", sharedProjectKey})
		if err == nil || !strings.Contains(err.Error(), "memory forget") {
			t.Fatalf("forget answered (%q, %v), want a refusal that names the command", out, err)
		}
		if _, held := vault.nodes[sharedProjectKey]; !held {
			t.Fatal("the refused command deleted the node")
		}
	})
}

func TestTheDaemonAnswersAMemoryCommandInTheLanguageOfItsSession(t *testing.T) {
	registerLocalMemoryTrap(t)
	st := governedProjectWithStrayViewer(t)
	if _, err := st.SetSessionLanguage("stray", "fr"); err != nil {
		t.Fatal(err)
	}
	h := projectHub(t, st, heldMemory{sharedProjectVault()})
	want := cli.Localize(clitext.NewMessages(), projects.ErrSessionRole, i18n.French).Error()
	eachWayToASession(t, h, "stray", func(t *testing.T, socket string) {
		t.Helper()
		if _, err := runInsideSession(t, socket, []string{"memory", "list"}); err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("err = %v, want the french %q", err, want)
		}
	})
}

func TestADaemonWhoseRemoteMemoryIsUnreachableSaysSo(t *testing.T) {
	opened := registerLocalMemoryTrap(t)
	h := projectHub(t, governedProjectWithStrayViewer(t), unreachableRemoteMemory())
	eachWayToASession(t, h, "lead", func(t *testing.T, socket string) {
		t.Helper()
		out, err := runInsideSession(t, socket, []string{"memory", "search", "--text", "api"})
		if err == nil || !strings.Contains(err.Error(), "a NATS server off this machine needs") {
			t.Fatalf("search answered (%q, %v), want an error that names the remote memory", out, err)
		}
	})
	if n := opened.Load(); n != 0 {
		t.Errorf("a local memory was opened %d time(s), want 0", n)
	}
}

func TestAOneShotTurnOfTheDaemonFailsWithoutItsRemoteMemory(t *testing.T) {
	opened := registerLocalMemoryTrap(t)
	st := governedProjectWithStrayViewer(t)
	h := projectHub(t, st, heldMemory{sharedProjectVault()})
	h.sessions.memories = unreachableRemoteMemory()
	runtime := h.seeds.runtime()
	runtime.asked = seedDesk(t)
	_, err := runOneShotSeedIDWithRuntime(t.Context(), st, "lead", "recall", turn.NewID(), runtime)
	if err == nil || !strings.Contains(err.Error(), "a NATS server off this machine needs") {
		t.Fatalf("err = %v, want an error that names the remote memory", err)
	}
	if n := opened.Load(); n != 0 {
		t.Errorf("a local memory was opened %d time(s), want 0", n)
	}
}

func TestTheSkillWatchOfTheDaemonAsksItsRemoteMemory(t *testing.T) {
	statePath, layout := movableSessionState(t), isolatedRuntimeDir(t)
	opened := registerLocalMemoryTrap(t)
	t.Setenv(connectStandInEnv, "1")
	asked := make(chan struct{})
	remote := memorylink.NewRemote(clitext.NewMessages(), func() (*memorylink.Resolver, error) {
		close(asked)
		return nil, memorylink.ErrNATSNeedsTLSURL
	})
	ctx, cancel := context.WithCancel(t.Context())
	ended := make(chan error, 1)
	go func() {
		ended <- RunHub(ctx, clitext.NewMessages(), nil, nil, Options{StatePath: statePath, Runtime: layout, Warnings: io.Discard, RemoteMemory: remote})
	}()
	select {
	case <-asked:
	case err := <-ended:
		ended <- err
		t.Errorf("the hub stopped before its skill watch asked the remote memory: %v", err)
	case <-time.After(30 * time.Second):
		t.Error("the skill watch never asked the remote memory")
	}
	cancel()
	if err := <-ended; err != nil && !errors.Is(err, context.Canceled) {
		t.Errorf("RunHub = %v", err)
	}
	if n := opened.Load(); n != 0 {
		t.Errorf("a local memory was opened %d time(s), want 0", n)
	}
}

func registryWithoutDaemon(t *testing.T, sessionSocket string, remote *memorylink.Remote) *cli.Registry {
	t.Helper()
	stateDir := t.TempDir()
	t.Setenv("HERRSCHER_STATE_DIR", stateDir)
	t.Setenv(envx.CommandSocketVar, sessionSocket)
	statePath := filepath.Join(stateDir, "state.json")
	solo := state.Session{Person: authz.LocalPersonID, Name: "solo", ChannelID: "channel", Incarnation: "solo"}
	if err := state.NewState(statePath).AddSessionInSlot(solo, nil); err != nil {
		t.Fatal(err)
	}
	reg, err := NewRegistry(t.Context(), clitext.NewMessages(), nil, Options{
		Runtime:      isolatedRuntimeDir(t),
		StatePath:    statePath,
		ConfigPath:   filepath.Join(stateDir, "config.json"),
		Language:     i18n.English,
		Warnings:     io.Discard,
		Instance:     instance.Request{Instance: instance.Setting{Value: "inst"}},
		RemoteMemory: remote,
	})
	if err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestACommandWithoutADaemonOpensTheRemoteMemoryOfItsOptions(t *testing.T) {
	opened := registerLocalMemoryTrap(t)
	plugin.Default.Register(probingPlugin(t))
	reg := registryWithoutDaemon(t, "", unreachableRemoteMemory())
	for _, argv := range [][]string{
		{"memory", "search", "--text", "vault"},
		{"memory", "probe"},
		{"skill", "list"},
		{"session", "seed", "--name", "solo", "--task", "recall"},
	} {
		_, err := dispatchText(WithLocalOperator(t.Context()), reg, argv)
		if !errors.Is(err, memorylink.ErrNATSNeedsTLSURL) {
			t.Errorf("%v answered %v, want the failure of the remote memory", argv, err)
		}
	}
	if n := opened.Load(); n != 0 {
		t.Errorf("a local memory was opened %d time(s), want 0", n)
	}
}

func TestASessionWhoseDaemonIsGoneIsNotAnsweredFromALocalMemory(t *testing.T) {
	opened := registerLocalMemoryTrap(t)
	socket := filepath.Join(t.TempDir(), "gone.sock")
	reg := registryWithoutDaemon(t, socket, nil)
	_, err := dispatchText(WithLocalOperator(t.Context()), reg, []string{"memory", "list"})
	gone, typed := errors.AsType[*daemonlink.NotRunningError](err)
	if !typed || gone.Socket != socket {
		t.Fatalf("err = %v, want a NotRunningError for %s", err, socket)
	}
	if n := opened.Load(); n != 0 {
		t.Errorf("a local memory was opened %d time(s), want 0", n)
	}
}
