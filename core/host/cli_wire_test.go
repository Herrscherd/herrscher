package host

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/backendfixture"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

var errStopAfterGuard = errors.New("stopped after the account guard")

type stoppingWorktrees struct{}

func (stoppingWorktrees) Checkout(context.Context, string, string, string) (worktree.Checkout, error) {
	return worktree.Checkout{}, errStopAfterGuard
}

func (stoppingWorktrees) PreExisting(context.Context, string, string) bool { return false }

func (stoppingWorktrees) Path(string, string) string { return "" }

func (stoppingWorktrees) Branch(string) string { return "" }

func (stoppingWorktrees) BranchAt(context.Context, string) (string, error) {
	return "", errStopAfterGuard
}

func (stoppingWorktrees) RemoveAt(context.Context, string, string, bool) error {
	return errStopAfterGuard
}

func (stoppingWorktrees) Scratch(string, string) (string, error) { return "", errStopAfterGuard }

func (stoppingWorktrees) ScratchPath(string, string) string { return "" }

func (stoppingWorktrees) RemoveScratchAt(string, string) error { return errStopAfterGuard }

func TestWiredManagerRefusesAnUnknownAccount(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	name, err := contracts.ParseProfileName("perso")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (accounts.Store{Root: accounts.DefaultRoot(home)}).Create(backendfixture.Kind, name); err != nil {
		t.Fatal(err)
	}
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.SetHome(state.HomeRef{ID: "home", Type: "forum"}); err != nil {
		t.Fatal(err)
	}
	hdl := newManagerHandler(t.Context(), newHostMessages(), clitext.NewMessages(), Deps{}, Options{DefaultCmd: backendfixture.Kind}, t.TempDir(), st, nil, stoppingWorktrees{}, serviceUpdater{}, agent.NewStore(t.TempDir()), nil)
	create := mustCommand(t, handlerSessionCmds(t, hdl), "session", "create")
	if _, runErr := create.Run(WithLocalOperator(t.Context()), sessionCreateInput("ghost-session", "ghost")); !errors.Is(runErr, accounts.ErrNotFound) {
		t.Fatalf("session create with an unknown account: err %v, want accounts.ErrNotFound", runErr)
	}
	registerBackendKinds(t, backendfixture.Kind, "otherkind")
	t.Setenv("HERRSCHER_BACKEND", "")
	bare := newManagerHandler(t.Context(), newHostMessages(), clitext.NewMessages(), Deps{}, Options{}, t.TempDir(), st, nil, stoppingWorktrees{}, serviceUpdater{}, agent.NewStore(t.TempDir()), nil)
	bareCreate := mustCommand(t, handlerSessionCmds(t, bare), "session", "create")
	noVendor := contracts.Input{Args: map[string]string{"name": "ghost-novendor", "account": "ghost"}}
	if _, runErr := bareCreate.Run(WithLocalOperator(t.Context()), noVendor); !errors.Is(runErr, manager.ErrAccountVendor) {
		t.Fatalf("session create with an account and no resolvable vendor: err %v, want manager.ErrAccountVendor", runErr)
	}
	if _, runErr := create.Run(WithLocalOperator(t.Context()), sessionCreateInput("perso-session", "perso")); !errors.Is(runErr, errStopAfterGuard) {
		t.Fatalf("session create with a known account: err %v, want the placement to be reached", runErr)
	}
}

func TestWiredSessionVerbsRenderInTheOperatorLanguage(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.SetHome(state.HomeRef{ID: "home", Type: "forum"}); err != nil {
		t.Fatal(err)
	}
	if err := st.AddSessionInSlot(state.Session{Person: state.LocalPersonID, Name: "budget-fr", Vendor: backendfixture.Kind}, nil); err != nil {
		t.Fatal(err)
	}
	hdl := newManagerHandler(t.Context(), newHostMessages(), clitext.NewMessages(), Deps{}, Options{DefaultCmd: backendfixture.Kind, Language: i18n.French}, t.TempDir(), st, nil, stoppingWorktrees{}, serviceUpdater{}, agent.NewStore(t.TempDir()), nil)
	reg := cli.NewRegistry(clitext.NewMessages())
	mountSessionSettingsForTest(t, reg, st, hdl)
	result, err := reg.Run(principalCtx(t, authz.LocalPrincipal), []string{nsSession, "set-budget"}, contracts.Input{Args: map[string]string{"name": "budget-fr", "cost-cap": "5"}})
	if err != nil {
		t.Fatalf("set-budget: %v", err)
	}
	got, ok := renderedOK(result, false)
	if !ok || !strings.Contains(got, "budget mis à jour") {
		t.Fatalf("set-budget reply = %q, want it rendered in the operator language (French)", got)
	}
}

func sessionCreateInput(name, account string) contracts.Input {
	return contracts.Input{Args: map[string]string{"name": name, "vendor": backendfixture.Kind, "account": account}}
}

func mustCommand(t *testing.T, cmds []contracts.Cmd, path ...string) contracts.Cmd {
	t.Helper()
	for index := range cmds {
		if slices.Equal(cmds[index].Path, path) {
			return cmds[index]
		}
	}
	t.Fatalf("command %v is not registered", path)
	return contracts.Cmd{}
}

func TestWiredManagerRefusesAccountWithRemoteBackend(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.SetHome(state.HomeRef{ID: "home", Type: "forum"}); err != nil {
		t.Fatal(err)
	}
	remote := make(map[contracts.Category]bool)
	remote[contracts.CategoryBackend] = true
	options := Options{DefaultCmd: backendfixture.Kind, RemoteCategories: remote}
	hdl := newManagerHandler(t.Context(), newHostMessages(), clitext.NewMessages(), Deps{}, options, t.TempDir(), st, nil, stoppingWorktrees{}, serviceUpdater{}, agent.NewStore(t.TempDir()), nil)
	create := mustCommand(t, handlerSessionCmds(t, hdl), "session", "create")
	if _, runErr := create.Run(WithLocalOperator(t.Context()), sessionCreateInput("remote-session", "perso")); !errors.Is(runErr, manager.ErrAccountRemote) {
		t.Fatalf("session create with an account and a remote backend: err %v, want manager.ErrAccountRemote before any placement", runErr)
	}
}

func TestWiredManagerResolvesTheVendorFromTheBackendEnvironment(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	registerBackendKinds(t, backendfixture.Kind, "otherkind")
	t.Setenv("HERRSCHER_BACKEND", backendfixture.Kind)
	name, err := contracts.ParseProfileName("pro")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (accounts.Store{Root: accounts.DefaultRoot(home)}).Create(backendfixture.Kind, name); err != nil {
		t.Fatal(err)
	}
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.SetHome(state.HomeRef{ID: "home", Type: "forum"}); err != nil {
		t.Fatal(err)
	}
	hdl := newManagerHandler(t.Context(), newHostMessages(), clitext.NewMessages(), Deps{}, Options{DefaultCmd: backendfixture.Kind}, t.TempDir(), st, nil, stoppingWorktrees{}, serviceUpdater{}, agent.NewStore(t.TempDir()), nil)
	create := mustCommand(t, handlerSessionCmds(t, hdl), "session", "create")
	noVendor := contracts.Input{Args: map[string]string{"name": "pro-session", "account": "pro"}}
	if _, runErr := create.Run(WithLocalOperator(t.Context()), noVendor); !errors.Is(runErr, errStopAfterGuard) {
		t.Fatalf("session create with account pro and vendor from HERRSCHER_BACKEND=%s: err %v, want the placement to be reached", backendfixture.Kind, runErr)
	}
}

func TestWiredManagerChecksTheAccountOfAnAgent(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	name, err := contracts.ParseProfileName("pro")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (accounts.Store{Root: accounts.DefaultRoot(home)}).Create(backendfixture.Kind, name); err != nil {
		t.Fatal(err)
	}
	agents := agent.NewStore(t.TempDir())
	if _, err := agents.Create(agent.CreateSpec{Name: "bot"}); err != nil {
		t.Fatal(err)
	}
	setAgentAccount := func(profile string) {
		if err := os.WriteFile(filepath.Join(agents.Root(), "bot", "account"), []byte(profile+"\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.SetHome(state.HomeRef{ID: "home", Type: "forum"}); err != nil {
		t.Fatal(err)
	}
	hdl := newManagerHandler(t.Context(), newHostMessages(), clitext.NewMessages(), Deps{}, Options{DefaultCmd: backendfixture.Kind}, t.TempDir(), st, nil, stoppingWorktrees{}, serviceUpdater{}, agents, nil)
	create := mustCommand(t, handlerSessionCmds(t, hdl), "session", "create")
	agentInput := contracts.Input{Args: map[string]string{"name": "bot-session", "agent": "bot", "vendor": backendfixture.Kind}}

	setAgentAccount("ghost")
	_, runErr := create.Run(WithLocalOperator(t.Context()), agentInput)
	if !errors.Is(runErr, accounts.ErrNotFound) {
		t.Fatalf("session create for an agent whose account is missing: err %v, want accounts.ErrNotFound", runErr)
	}
	if !strings.Contains(runErr.Error(), `the account of agent "bot"`) {
		t.Fatalf("err %q must say the account comes from the agent", runErr)
	}

	setAgentAccount("pro")
	if _, runErr := create.Run(WithLocalOperator(t.Context()), agentInput); !errors.Is(runErr, errStopAfterGuard) {
		t.Fatalf("session create for an agent whose account exists: err %v, want the placement to be reached", runErr)
	}
}

func TestWiredManagerValidatesMemoryProjectBeforeTheAccount(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.SetHome(state.HomeRef{ID: "home", Type: "forum"}); err != nil {
		t.Fatal(err)
	}
	hdl := newManagerHandler(t.Context(), newHostMessages(), clitext.NewMessages(), Deps{}, Options{DefaultCmd: backendfixture.Kind}, t.TempDir(), st, nil, stoppingWorktrees{}, serviceUpdater{}, agent.NewStore(t.TempDir()), nil)
	create := mustCommand(t, handlerSessionCmds(t, hdl), "session", "create")
	input := contracts.Input{Args: map[string]string{"name": "mp-session", "vendor": backendfixture.Kind, "account": "ghost", "memory-project": "a/b"}}
	_, runErr := create.Run(WithLocalOperator(t.Context()), input)
	var invalid *manager.InvalidValueError
	if !errors.As(runErr, &invalid) || invalid.Field != "memory-project" {
		t.Fatalf("err %v, want the memory-project validation before the account check", runErr)
	}
}

func TestWiredManagerWrapsEveryRefusalOfAnAgentAccount(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	name, err := contracts.ParseProfileName("pro")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (accounts.Store{Root: accounts.DefaultRoot(home)}).Create(backendfixture.Kind, name); err != nil {
		t.Fatal(err)
	}
	agents := agent.NewStore(t.TempDir())
	if _, err := agents.Create(agent.CreateSpec{Name: "far", Host: "elsewhere"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(agents.Root(), "far", "account"), []byte("pro\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.SetHome(state.HomeRef{ID: "home", Type: "forum"}); err != nil {
		t.Fatal(err)
	}
	hdl := newManagerHandler(t.Context(), newHostMessages(), clitext.NewMessages(), Deps{}, Options{DefaultCmd: backendfixture.Kind}, t.TempDir(), st, nil, stoppingWorktrees{}, serviceUpdater{}, agents, nil)
	create := mustCommand(t, handlerSessionCmds(t, hdl), "session", "create")
	_, runErr := create.Run(WithLocalOperator(t.Context()), contracts.Input{Args: map[string]string{"name": "far-session", "agent": "far", "vendor": backendfixture.Kind}})
	if !errors.Is(runErr, manager.ErrAccountHost) {
		t.Fatalf("session create for an agent on another host with its account: err %v, want manager.ErrAccountHost", runErr)
	}
	if !strings.Contains(runErr.Error(), `the account of agent "far"`) {
		t.Fatalf("err %q must say the host refusal comes from the agent's account", runErr)
	}
}
