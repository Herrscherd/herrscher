package host

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/memorylink"
	"github.com/Herrscherd/herrscher/core/plugincmd"
)

func mustName(t *testing.T, text string) contracts.Name {
	t.Helper()
	name, err := contracts.ParseName(text)
	if err != nil {
		t.Fatalf("name %q: %v", text, err)
	}
	return name
}

func noopRun(context.Context, contracts.Input) (contracts.Result, error) {
	return contracts.DataResult("ok"), nil
}

func memoryPlugin(factory contracts.MemoryCommands) contracts.Plugin {
	return contracts.Plugin{Manifest: contracts.Manifest{Kind: "memory-plugin", Category: contracts.CategoryOrchestrator}, MemoryCommands: factory}
}

func memoryPluginOf(nodes ...contracts.FamilyNode) contracts.Plugin {
	return memoryPlugin(func(contracts.MemoryLender) ([]contracts.FamilyNode, error) { return nodes, nil })
}

func mountPlugins(t *testing.T, reg *cli.Registry, needs plugincmd.Needs) {
	t.Helper()
	if refused := plugincmd.Mount(reg, needs); len(refused) != 0 {
		t.Fatalf("the plugins were refused: %v", refused)
	}
}

func memoryRegistry(t *testing.T) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountMemoryFamily(reg, clitext.NewMessages(), func() i18n.Language { return i18n.English }, nil, memorylink.NewLocal(clitext.NewMessages())); err != nil {
		t.Fatalf("mountMemoryFamily: %v", err)
	}
	return reg
}

func skillApproveHub(t *testing.T, st *state.State) *hub {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	skills, err := skillFamily(clitext.NewMessages(), func() i18n.Language { return i18n.English }, st, memorylink.NewLocal(clitext.NewMessages()))
	if err != nil {
		t.Fatalf("skillFamily: %v", err)
	}
	if err := reg.MountNative(skills); err != nil {
		t.Fatalf("mount skill family: %v", err)
	}
	approve := contracts.Family(mustName(t, "skill"), contracts.RoleOperator, contracts.Leaf(mustName(t, "approve"), contracts.EffectAdmin, noopRun).Access(contracts.ResourceConnection))
	mountPlugins(t, reg, plugincmd.Needs{Plugins: []contracts.Plugin{memoryPluginOf(approve)}, Lend: memorylink.Lend(memorylink.NewLocal(clitext.NewMessages()))})
	return testHub(t, &hub{messages: clitext.NewMessages(), warnings: io.Discard, st: st, reg: reg, live: make(map[string]liveSession)})
}

func TestAPluginSkillApproveIsRefusedToAStewardSession(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue"}}, map[string]string{"session:revue": "steward"})
	h := skillApproveHub(t, st)
	if _, err := h.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue")), []string{"skill", "approve"}); err == nil {
		t.Fatal("a plugin skill approve ran for a steward session")
	}
}

func TestAPluginSkillApproveIsRefusedToAnAgentSession(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue"}}, nil)
	h := skillApproveHub(t, st)
	if _, err := h.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue")), []string{"skill", "approve"}); err == nil {
		t.Fatal("a plugin skill approve ran for an agent session")
	}
}

func TestAPluginSkillApproveIsAdmittedToAnOperator(t *testing.T) {
	st := authzState(t, nil, map[string]string{"chat:1": "operator"})
	h := skillApproveHub(t, st)
	ctx := authz.WithPrincipal(context.Background(), authz.Principal{ID: "chat:1"})
	if _, err := h.authorize(ctx, []string{"skill", "approve"}); err != nil {
		t.Fatalf("an operator was refused a plugin skill approve: %v", err)
	}
}

func memoryKindHub(t *testing.T, st *state.State, cmds ...contracts.Command) *hub {
	t.Helper()
	reg := memoryRegistry(t)
	mountPlugins(t, reg, plugincmd.Needs{Gateways: gatewayFamiliesOf(t, "memory", cmds...)})
	return testHub(t, &hub{messages: clitext.NewMessages(), warnings: io.Discard, st: st, reg: reg, live: make(map[string]liveSession)})
}

func TestAGatewayOfKindMemoryMountsIntoTheOpenMemoryFamily(t *testing.T) {
	h := memoryKindHub(t, authzState(t, nil, nil), pluginReadLeaf(t, "probe"))
	if !h.reg.Contributed([]string{"memory", "probe"}) {
		t.Fatal("the gateway's leaf is not mounted into the open memory family")
	}
}

func TestAMemoryAdminLeafWithAccessIsRefusedToASession(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "agent"}}, map[string]string{"session:revue": "steward"})
	sync := contracts.Leaf(mustName(t, "sync"), contracts.EffectAdmin, noopRun).Access(contracts.ResourceConnection)
	h := memoryKindHub(t, st, sync)
	for _, session := range []string{"revue", "agent"} {
		if _, err := h.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal(session)), []string{"memory", "sync"}); err == nil {
			t.Fatalf("a memory admin leaf ran for the session %s", session)
		}
	}
}

func TestAMemoryLeafWithAccessIsAdmittedToAnOperator(t *testing.T) {
	st := authzState(t, nil, map[string]string{"chat:1": "operator"})
	sync := contracts.Leaf(mustName(t, "sync"), contracts.EffectAdmin, noopRun).Access(contracts.ResourceConnection)
	h := memoryKindHub(t, st, sync)
	ctx := authz.WithPrincipal(context.Background(), authz.Principal{ID: "chat:1"})
	if _, err := h.authorize(ctx, []string{"memory", "sync"}); err != nil {
		t.Fatalf("an operator was refused a memory leaf with an Access: %v", err)
	}
}

func pluginReadLeaf(t *testing.T, name string) contracts.Command {
	t.Helper()
	return contracts.Leaf(mustName(t, name), contracts.EffectRead, keyedRun).Access(contracts.ResourceConnection)
}

func TestAGatewayVerbDeclaringItsAccessRunsForAStewardAndAnAgent(t *testing.T) {
	channel := mustName(t, "channel")
	post := contracts.Leaf(mustName(t, "post"), contracts.EffectRead, keyedRun).Access(contracts.ResourceFolder)
	reg := cli.NewRegistry(clitext.NewMessages())
	mountPlugins(t, reg, plugincmd.Needs{Gateways: gatewayFamiliesOf(t, "alpha", contracts.Group(channel, post))})
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "agent"}}, map[string]string{"session:revue": "steward"})
	h := testHub(t, &hub{messages: clitext.NewMessages(), warnings: io.Discard, st: st, reg: reg, live: make(map[string]liveSession)})
	for _, session := range []string{"revue", "agent"} {
		if _, err := h.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal(session)), []string{"alpha", "channel", "post"}); err != nil {
			t.Fatalf("%s was refused the declared gateway verb: %v", session, err)
		}
	}
}

func TestPluginMemoryVerbsRunAgainstTheFirstMemory(t *testing.T) {
	mem := useFakeMemory(t, &fakeMemory{nodes: make(map[string]contracts.Node)})
	var received contracts.Memory
	plugin := memoryPlugin(func(lend contracts.MemoryLender) ([]contracts.FamilyNode, error) {
		run := func(ctx context.Context, _ contracts.Input) (contracts.Result, error) {
			return lend(ctx, func(m contracts.Memory) (contracts.Result, error) {
				received = m
				return contracts.Result{}, nil
			})
		}
		return []contracts.FamilyNode{contracts.Family(mustName(t, "memory"), contracts.RoleOperator, contracts.Leaf(mustName(t, "probe"), contracts.EffectRead, run).Access(contracts.ResourceConnection))}, nil
	})
	reg := memoryRegistry(t)
	mountPlugins(t, reg, plugincmd.Needs{Plugins: []contracts.Plugin{plugin}, Lend: memorylink.Lend(memorylink.NewLocal(clitext.NewMessages()))})
	if _, err := reg.Dispatch(context.Background(), []string{"memory", "probe"}); err != nil {
		t.Fatalf("dispatch: %v", err)
	}
	if received != mem {
		t.Fatalf("verb ran against %v, want the first memory %v", received, mem)
	}
}

type unexpectedNoticeError struct {
	cause error
}

func (e unexpectedNoticeError) Error() string { return e.cause.Error() }

func (e unexpectedNoticeError) Notice() contracts.Notice {
	return contracts.Notice{Code: contracts.CodeUnexpected, Args: []contracts.Arg{contracts.Text("Detail", e.cause.Error())}}
}

func TestAPluginMemoryVerbFailureReachesTheFrenchNotice(t *testing.T) {
	useFakeMemory(t, &fakeMemory{nodes: make(map[string]contracts.Node)})
	failing := func(context.Context, contracts.Input) (contracts.Result, error) {
		return contracts.Result{}, unexpectedNoticeError{cause: errors.New("store locked")}
	}
	plugin := memoryPlugin(func(contracts.MemoryLender) ([]contracts.FamilyNode, error) {
		return []contracts.FamilyNode{contracts.Family(mustName(t, "memory"), contracts.RoleOperator, contracts.Leaf(mustName(t, "probe"), contracts.EffectRead, failing).Access(contracts.ResourceConnection))}, nil
	})
	reg := memoryRegistry(t)
	mountPlugins(t, reg, plugincmd.Needs{Plugins: []contracts.Plugin{plugin}, Lend: memorylink.Lend(memorylink.NewLocal(clitext.NewMessages()))})
	_, err := reg.Dispatch(context.Background(), []string{"memory", "probe"})
	if err == nil {
		t.Fatal("the failing plugin verb returned no error")
	}
	if got := cli.Localize(clitext.NewMessages(), err, i18n.French).Error(); !strings.Contains(got, "erreur inattendue") {
		t.Fatalf("the failure reached the operator as %q, want the French unexpected notice", got)
	}
}

func buildRegistryWithConnectors(t *testing.T, warnings io.Writer, connectors []*contracts.Connector, plugins []contracts.Plugin, commands plugincmd.Collected) (*cli.Registry, hostDeps, error) {
	t.Helper()
	saved := contracts.Default
	t.Cleanup(func() { contracts.Default = saved })
	contracts.Default = contracts.Registry{}
	for index := range plugins {
		contracts.Default.Register(plugins[index])
	}
	ctx := t.Context()
	dir := t.TempDir()
	store := state.NewState(filepath.Join(dir, "state.json"))
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	options := Options{Runtime: testRuntime(t), StatePath: filepath.Join(dir, "state.json"), DefaultCmd: "banyan", Language: i18n.English, Warnings: warnings, Connectors: connectors, GatewayCommands: commands}
	return buildTestRegistry(ctx, options, store, sup, testApprovals(t), newSessionTable(clitext.NewMessages(), nil, nil))
}
