package host

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func neutralMemoryVerb(access *contracts.Access) contracts.MemoryVerb {
	return neutralMemoryVerbAt([]string{"memory", "probe"}, access)
}

func neutralMemoryVerbAt(path []string, access *contracts.Access) contracts.MemoryVerb {
	cmd := contracts.New(path...)
	if access != nil {
		cmd = cmd.Access(access.Resource, access.Level)
	}
	return contracts.MemoryVerb{
		Cmd: mustCmd(cmd.Do(nil)),
		Run: func(context.Context, contracts.Memory, contracts.Input) (contracts.Result, error) {
			return contracts.Result{}, nil
		},
	}
}

func adminAccess() *contracts.Access {
	return &contracts.Access{Resource: contracts.ResourceFolder, Level: contracts.LevelAdmin}
}

func memoryFamilyRegistry(t *testing.T) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountMemoryFamily(reg, newHostMessages(), clitext.NewMessages(), func() i18n.Language { return i18n.English }, nil); err != nil {
		t.Fatalf("mountMemoryFamily: %v", err)
	}
	return reg
}

func pluginMemoryHub(t *testing.T, st *state.State, verbs ...contracts.MemoryVerb) *hub {
	t.Helper()
	reg := memoryFamilyRegistry(t)
	if err := addPluginMemoryVerbs(reg, newHostMessages(), verbs); err != nil {
		t.Fatalf("addPluginMemoryVerbs: %v", err)
	}
	return testHub(t, &hub{classOf: noConnectorVerbs, messages: newHostMessages(), cliMessages: clitext.NewMessages(), warnings: io.Discard, st: st, reg: reg, live: make(map[string]liveSession)})
}

func TestAPluginAdminMemoryVerbIsRefusedToAStewardSession(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue"}}, map[string]string{"session:revue": "steward"})
	h := pluginMemoryHub(t, st, neutralMemoryVerb(adminAccess()))
	if _, err := h.authorize(withSessionPrincipal(context.Background(), "revue"), []string{"memory", "probe"}); err == nil {
		t.Fatal("a plugin admin memory verb ran for a steward session")
	}
}

func TestAPluginAdminMemoryVerbIsRefusedToAnAgentSession(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue"}}, nil)
	h := pluginMemoryHub(t, st, neutralMemoryVerb(adminAccess()))
	if _, err := h.authorize(withSessionPrincipal(context.Background(), "revue"), []string{"memory", "probe"}); err == nil {
		t.Fatal("a plugin admin memory verb ran for an agent session")
	}
}

func TestAPluginAdminMemoryVerbIsAdmittedToAnOperator(t *testing.T) {
	st := authzState(t, nil, map[string]string{"chat:1": "operator"})
	h := pluginMemoryHub(t, st, neutralMemoryVerb(adminAccess()))
	ctx := context.WithValue(context.Background(), corePrincipalKey{}, authz.Principal{ID: "chat:1"})
	if _, err := h.authorize(ctx, []string{"memory", "probe"}); err != nil {
		t.Fatalf("an operator was refused a plugin admin memory verb: %v", err)
	}
}

func TestAPluginMemoryVerbWithoutDeclaredAccessIsRefusedToAStewardSession(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue"}}, map[string]string{"session:revue": "steward"})
	h := pluginMemoryHub(t, st, neutralMemoryVerb(nil))
	if _, err := h.authorize(withSessionPrincipal(context.Background(), "revue"), []string{"memory", "probe"}); err == nil {
		t.Fatal("a plugin memory verb with no declared access ran for a steward session")
	}
}

func TestPluginMemoryVerbsRunAgainstTheFirstMemory(t *testing.T) {
	mem := useFakeMemory(t, &fakeMemory{nodes: make(map[string]contracts.Node)})
	var received contracts.Memory
	verb := contracts.MemoryVerb{
		Cmd: mustCmd(contracts.New("memory", "probe").Do(nil)),
		Run: func(_ context.Context, m contracts.Memory, _ contracts.Input) (contracts.Result, error) {
			received = m
			return contracts.Result{}, nil
		},
	}
	reg := memoryFamilyRegistry(t)
	if err := addPluginMemoryVerbs(reg, newHostMessages(), []contracts.MemoryVerb{verb}); err != nil {
		t.Fatalf("addPluginMemoryVerbs: %v", err)
	}
	if _, err := reg.Dispatch(context.Background(), []string{"memory", "probe"}); err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	if received != mem {
		t.Fatalf("verb ran against %v, want the first memory %v", received, mem)
	}
}

func TestBuildRegistryOffersAPluginMemoryVerb(t *testing.T) {
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	contracts.Default.Register(contracts.Plugin{
		Manifest: contracts.Manifest{Kind: "fake-verbs", Category: contracts.CategoryOrchestrator},
		MemoryVerbs: []contracts.MemoryVerb{{
			Cmd: mustCmd(contracts.New("memory", "restore").Do(nil)),
			Run: func(context.Context, contracts.Memory, contracts.Input) (contracts.Result, error) {
				return contracts.Result{}, nil
			},
		}},
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	approvalTab := newApprovalTableWithNoMountedLeaf(io.Discard)
	sessionTab := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	st := state.NewState(t.TempDir() + "/s.json")
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	reg, _, err := buildTestRegistry(ctx, Options{Runtime: testRuntime(t), StatePath: t.TempDir() + "/s.json", DefaultCmd: "banyan", Language: i18n.English}, st, sup, nil, approvalTab, sessionTab)
	if err != nil {
		t.Fatal(err)
	}
	specs, err := reg.Specs(i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	for _, spec := range specs {
		if strings.Join(spec.Path, " ") == "memory restore" {
			return
		}
	}
	t.Fatal("memory restore, declared by a plugin, is not offered by the host registry")
}

type neutralUnexpectedError struct {
	cause error
}

func (e neutralUnexpectedError) Error() string { return e.cause.Error() }

func (e neutralUnexpectedError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeUnexpected, Args: []contracts.Arg{contracts.Text("Detail", e.cause.Error())}}
}

func TestAPluginMemoryVerbFailureReachesTheFrenchNotice(t *testing.T) {
	useFakeMemory(t, &fakeMemory{nodes: make(map[string]contracts.Node)})
	verb := contracts.MemoryVerb{
		Cmd: mustCmd(contracts.New("memory", "probe").Do(nil)),
		Run: func(context.Context, contracts.Memory, contracts.Input) (contracts.Result, error) {
			return contracts.Result{}, neutralUnexpectedError{cause: errors.New("store locked")}
		},
	}
	reg := memoryFamilyRegistry(t)
	if err := addPluginMemoryVerbs(reg, newHostMessages(), []contracts.MemoryVerb{verb}); err != nil {
		t.Fatalf("addPluginMemoryVerbs: %v", err)
	}
	_, err := reg.Dispatch(context.Background(), []string{"memory", "probe"})
	if err == nil {
		t.Fatal("the failing plugin verb returned no error")
	}
	if got := cli.Localize(clitext.NewMessages(), err, i18n.French).Error(); !strings.Contains(got, "erreur inattendue") {
		t.Fatalf("the failure reached the operator as %q, want the French unexpected notice", got)
	}
}
