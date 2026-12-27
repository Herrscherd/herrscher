package host

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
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
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/hostview"
	"github.com/Herrscherd/herrscher/core/internal/state/workplaceview"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

var errStopAfterGuard = errors.New("stopped after the account guard")

type stoppingWorktrees struct{}

func (stoppingWorktrees) Checkout(context.Context, string, string, string) (worktree.Checkout, error) {
	return worktree.Checkout{}, errStopAfterGuard
}

func (stoppingWorktrees) CheckoutBranch(context.Context, string, string, string, string) (worktree.Checkout, error) {
	return worktree.Checkout{}, errStopAfterGuard
}

func (stoppingWorktrees) DropBranch(context.Context, string, worktree.BranchCreation) (bool, error) {
	return false, nil
}

func (stoppingWorktrees) Resume(context.Context, string, string) (worktree.Checkout, error) {
	return worktree.Checkout{}, errors.New("resume is not faked")
}

func (stoppingWorktrees) PreExisting(context.Context, string, string) bool { return false }

func (stoppingWorktrees) Claim(string) (worktree.Claim, error) { return worktree.Claim{}, nil }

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

type stoppingHosts struct{ hostview.Placer }

func (stoppingHosts) Worktrees(string) (workplaceview.Worktrees, error) {
	return stoppingWorktrees{}, nil
}

func TestWiredLifeCycleRefusesAnUnknownAccount(t *testing.T) {
	userHome := t.TempDir()
	t.Setenv("HOME", userHome)
	name, err := contracts.ParseProfileName("perso")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (accounts.Store{Root: accounts.DefaultRoot(userHome)}).Create(backendfixture.Kind, name); err != nil {
		t.Fatal(err)
	}
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.SetHome(home.Ref{ID: "home", Type: "forum"}); err != nil {
		t.Fatal(err)
	}
	living := livingOver(t, Options{DefaultCmd: backendfixture.Kind}, t.TempDir(), st, nil, agent.NewStore(t.TempDir()))
	create := mountedLeaf(t, lifecycleRegistry(t, living), []string{nsSession, "create"})
	if _, runErr := create.Run(WithLocalOperator(t.Context()), sessionCreateInput("ghost-session", "ghost")); !errors.Is(runErr, accounts.ErrNotFound) {
		t.Fatalf("session create with an unknown account: err %v, want accounts.ErrNotFound", runErr)
	}
	registerBackendKinds(t, backendfixture.Kind, "otherkind")
	t.Setenv("HERRSCHER_BACKEND", "")
	bare := livingOver(t, Options{}, t.TempDir(), st, nil, agent.NewStore(t.TempDir()))
	bareCreate := mountedLeaf(t, lifecycleRegistry(t, bare), []string{nsSession, "create"})
	noVendor := contracts.Input{Args: map[string]string{"name": "ghost-novendor", "account": "ghost"}}
	if _, runErr := bareCreate.Run(WithLocalOperator(t.Context()), noVendor); !errors.Is(runErr, launch.ErrAccountVendor) {
		t.Fatalf("session create with an account and no resolvable vendor: err %v, want launch.ErrAccountVendor", runErr)
	}
	if _, runErr := create.Run(WithLocalOperator(t.Context()), sessionCreateInput("perso-session", "perso")); !errors.Is(runErr, errStopAfterGuard) {
		t.Fatalf("session create with a known account: err %v, want the placement to be reached", runErr)
	}
}

func TestWiredSessionVerbsRenderInTheOperatorLanguage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	st := state.NewState(path)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "budget-fr", Vendor: backendfixture.Kind}, nil); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	options := Options{Runtime: testRuntime(t), StatePath: path, DefaultCmd: backendfixture.Kind, Language: i18n.French, Warnings: io.Discard}
	reg, _, err := buildTestRegistry(ctx, options, st, supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil), nil, testApprovals(t), newSessionTable(clitext.NewMessages(), nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		verb  string
		value map[string]string
		want  string
	}{
		{"set-budget", map[string]string{"name": "budget-fr", "cost-cap": "5"}, "budget mis à jour"},
		{"rename", map[string]string{"name": "budget-fr", "to": "budget-fr"}, "porte déjà ce nom"},
	} {
		result, err := reg.Run(principalCtx(t, authz.LocalPrincipal), []string{nsSession, tc.verb}, contracts.Input{Args: tc.value})
		if err != nil {
			t.Fatalf("%s: %v", tc.verb, err)
		}
		if got, ok := renderedOK(result, false); !ok || !strings.Contains(got, tc.want) {
			t.Fatalf("%s reply = %q, want it rendered in the operator language (French)", tc.verb, got)
		}
	}
}

func sessionCreateInput(name, account string) contracts.Input {
	return contracts.Input{Args: map[string]string{"name": name, "vendor": backendfixture.Kind, "account": account}}
}

func TestWiredLifeCycleResolvesTheVendorFromTheBackendEnvironment(t *testing.T) {
	userHome := t.TempDir()
	t.Setenv("HOME", userHome)
	registerBackendKinds(t, backendfixture.Kind, "otherkind")
	t.Setenv("HERRSCHER_BACKEND", backendfixture.Kind)
	name, err := contracts.ParseProfileName("pro")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (accounts.Store{Root: accounts.DefaultRoot(userHome)}).Create(backendfixture.Kind, name); err != nil {
		t.Fatal(err)
	}
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.SetHome(home.Ref{ID: "home", Type: "forum"}); err != nil {
		t.Fatal(err)
	}
	living := livingOver(t, Options{DefaultCmd: backendfixture.Kind}, t.TempDir(), st, nil, agent.NewStore(t.TempDir()))
	create := mountedLeaf(t, lifecycleRegistry(t, living), []string{nsSession, "create"})
	noVendor := contracts.Input{Args: map[string]string{"name": "pro-session", "account": "pro"}}
	if _, runErr := create.Run(WithLocalOperator(t.Context()), noVendor); !errors.Is(runErr, errStopAfterGuard) {
		t.Fatalf("session create with account pro and vendor from HERRSCHER_BACKEND=%s: err %v, want the placement to be reached", backendfixture.Kind, runErr)
	}
}

func TestWiredLifeCycleChecksTheAccountOfAnAgent(t *testing.T) {
	userHome := t.TempDir()
	t.Setenv("HOME", userHome)
	name, err := contracts.ParseProfileName("pro")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (accounts.Store{Root: accounts.DefaultRoot(userHome)}).Create(backendfixture.Kind, name); err != nil {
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
	if err := st.SetHome(home.Ref{ID: "home", Type: "forum"}); err != nil {
		t.Fatal(err)
	}
	living := livingOver(t, Options{DefaultCmd: backendfixture.Kind}, t.TempDir(), st, nil, agents)
	create := mountedLeaf(t, lifecycleRegistry(t, living), []string{nsSession, "create"})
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

func TestWiredLifeCycleValidatesMemoryProjectBeforeTheAccount(t *testing.T) {
	userHome := t.TempDir()
	t.Setenv("HOME", userHome)
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.SetHome(home.Ref{ID: "home", Type: "forum"}); err != nil {
		t.Fatal(err)
	}
	living := livingOver(t, Options{DefaultCmd: backendfixture.Kind}, t.TempDir(), st, nil, agent.NewStore(t.TempDir()))
	create := mountedLeaf(t, lifecycleRegistry(t, living), []string{nsSession, "create"})
	input := contracts.Input{Args: map[string]string{"name": "mp-session", "vendor": backendfixture.Kind, "account": "ghost", "memory-project": "a/b"}}
	_, runErr := create.Run(WithLocalOperator(t.Context()), input)
	var invalid *cli.InvalidValueError
	if !errors.As(runErr, &invalid) || invalid.Field != "memory-project" {
		t.Fatalf("err %v, want the memory-project validation before the account check", runErr)
	}
}

func TestWiredLifeCycleRefusesAnAgentOnAnUnregisteredHost(t *testing.T) {
	userHome := t.TempDir()
	t.Setenv("HOME", userHome)
	name, err := contracts.ParseProfileName("pro")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (accounts.Store{Root: accounts.DefaultRoot(userHome)}).Create(backendfixture.Kind, name); err != nil {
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
	if err := st.SetHome(home.Ref{ID: "home", Type: "forum"}); err != nil {
		t.Fatal(err)
	}
	living := livingOver(t, Options{DefaultCmd: backendfixture.Kind}, t.TempDir(), st, nil, agents)
	create := mountedLeaf(t, lifecycleRegistry(t, living), []string{nsSession, "create"})
	_, runErr := create.Run(WithLocalOperator(t.Context()), contracts.Input{Args: map[string]string{"name": "far-session", "agent": "far", "vendor": backendfixture.Kind}})
	if runErr == nil {
		t.Fatal("session create for an agent on a host that is not registered must be refused")
	}
	unknown, isUnknown := errors.AsType[*fleet.NotFoundError](runErr)
	if !isUnknown || unknown.Name != "elsewhere" {
		t.Fatalf("err %q must name the host the agent wants", runErr)
	}
	if recorded := st.SnapshotSessions(); len(recorded) != 0 {
		t.Fatalf("a refused creation recorded %+v", recorded)
	}
}
