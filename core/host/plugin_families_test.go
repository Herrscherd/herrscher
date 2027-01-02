package host

import (
	"context"
	"errors"
	"io"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/memorylink"
	"github.com/Herrscherd/herrscher/core/plugincmd"
)

func mustName(t *testing.T, text string) command.Name {
	t.Helper()
	name, err := command.ParseName(text)
	if err != nil {
		t.Fatalf("name %q: %v", text, err)
	}
	return name
}

func noopRun(context.Context, command.Input) (contracts.Result, error) {
	return contracts.DataResult("ok"), nil
}

func memoryPlugin(factory plugin.MemoryCommands) plugin.Plugin {
	return plugin.Plugin{Manifest: contracts.Manifest{Kind: "memory-plugin", Category: contracts.CategoryOrchestrator}, MemoryCommands: factory}
}

func memoryPluginOf(nodes ...command.FamilyNode) plugin.Plugin {
	return memoryPlugin(func(plugin.MemoryLender) ([]command.FamilyNode, error) { return nodes, nil })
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
	approve := command.Family(mustName(t, "skill"), contracts.RoleOperator,
		command.Leaf(mustName(t, "approve"), contracts.EffectAdmin, noopRun).Access(contracts.ResourceConnection),
		command.Leaf(mustName(t, "reject"), contracts.EffectAdmin, noopRun).Access(contracts.ResourceConnection))
	mountPlugins(t, reg, plugincmd.Needs{Plugins: []plugin.Plugin{memoryPluginOf(approve)}, Lend: memorylink.Lend(memorylink.NewLocal(clitext.NewMessages()))})
	return testHub(t, hubNeeds{store: st, reg: reg})
}

func TestAPluginSkillRejectIsRefusedToAStewardSession(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue"}}, map[string]string{"session:revue": "steward"})
	h := skillApproveHub(t, st)
	if _, err := h.door.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue")), []string{"skill", "reject"}); err == nil {
		t.Fatal("a plugin skill reject ran for a steward session")
	}
}

func TestAPluginSkillRejectIsRefusedToAnAgentSession(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue"}}, nil)
	h := skillApproveHub(t, st)
	if _, err := h.door.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue")), []string{"skill", "reject"}); err == nil {
		t.Fatal("a plugin skill reject ran for an agent session")
	}
}

func TestAPluginSkillRejectIsAdmittedToAnOperator(t *testing.T) {
	st := authzState(t, nil, map[string]string{"chat:1": "operator"})
	h := skillApproveHub(t, st)
	ctx := authz.WithPrincipal(context.Background(), authz.Principal{ID: "chat:1"})
	if _, err := h.door.authorize(ctx, []string{"skill", "reject"}); err != nil {
		t.Fatalf("an operator was refused a plugin skill reject: %v", err)
	}
}

func TestAPluginSkillApproveIsRefusedToAStewardSession(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue"}}, map[string]string{"session:revue": "steward"})
	h := skillApproveHub(t, st)
	if _, err := h.door.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue")), []string{"skill", "approve"}); err == nil {
		t.Fatal("a plugin skill approve ran for a steward session")
	}
}

func TestAPluginSkillApproveIsRefusedToAnAgentSession(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue"}}, nil)
	h := skillApproveHub(t, st)
	if _, err := h.door.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal("revue")), []string{"skill", "approve"}); err == nil {
		t.Fatal("a plugin skill approve ran for an agent session")
	}
}

func TestAPluginSkillApproveIsAdmittedToAnOperator(t *testing.T) {
	st := authzState(t, nil, map[string]string{"chat:1": "operator"})
	h := skillApproveHub(t, st)
	ctx := authz.WithPrincipal(context.Background(), authz.Principal{ID: "chat:1"})
	if _, err := h.door.authorize(ctx, []string{"skill", "approve"}); err != nil {
		t.Fatalf("an operator was refused a plugin skill approve: %v", err)
	}
}

func memoryKindHub(t *testing.T, st *state.State, cmds ...command.Command) *hub {
	t.Helper()
	reg := memoryRegistry(t)
	mountPlugins(t, reg, plugincmd.Needs{Gateways: gatewayFamiliesOf(t, "memory", cmds...)})
	return testHub(t, hubNeeds{store: st, reg: reg})
}

func TestAGatewayOfKindMemoryMountsIntoTheOpenMemoryFamily(t *testing.T) {
	h := memoryKindHub(t, authzState(t, nil, nil), pluginReadLeaf(t, "probe"))
	if !h.reg.Contributed([]string{"memory", "probe"}) {
		t.Fatal("the gateway's leaf is not mounted into the open memory family")
	}
}

func TestAMemoryAdminLeafWithAccessIsRefusedToASession(t *testing.T) {
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "agent"}}, map[string]string{"session:revue": "steward"})
	sync := command.Leaf(mustName(t, "sync"), contracts.EffectAdmin, noopRun).Access(contracts.ResourceConnection)
	h := memoryKindHub(t, st, sync)
	for _, session := range []string{"revue", "agent"} {
		if _, err := h.door.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal(session)), []string{"memory", "sync"}); err == nil {
			t.Fatalf("a memory admin leaf ran for the session %s", session)
		}
	}
}

func TestAMemoryLeafWithAccessIsAdmittedToAnOperator(t *testing.T) {
	st := authzState(t, nil, map[string]string{"chat:1": "operator"})
	sync := command.Leaf(mustName(t, "sync"), contracts.EffectAdmin, noopRun).Access(contracts.ResourceConnection)
	h := memoryKindHub(t, st, sync)
	ctx := authz.WithPrincipal(context.Background(), authz.Principal{ID: "chat:1"})
	if _, err := h.door.authorize(ctx, []string{"memory", "sync"}); err != nil {
		t.Fatalf("an operator was refused a memory leaf with an Access: %v", err)
	}
}

func pluginReadLeaf(t *testing.T, name string) command.Command {
	t.Helper()
	return command.Leaf(mustName(t, name), contracts.EffectRead, keyedRun).Access(contracts.ResourceConnection)
}

func TestAGatewayVerbDeclaringItsAccessRunsForAStewardAndAnAgent(t *testing.T) {
	channel := mustName(t, "channel")
	post := command.Leaf(mustName(t, "post"), contracts.EffectRead, keyedRun).Access(contracts.ResourceFolder)
	reg := cli.NewRegistry(clitext.NewMessages())
	mountPlugins(t, reg, plugincmd.Needs{Gateways: gatewayFamiliesOf(t, "alpha", command.Group(channel, post))})
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "agent"}}, map[string]string{"session:revue": "steward"})
	h := testHub(t, hubNeeds{store: st, reg: reg})
	for _, session := range []string{"revue", "agent"} {
		if _, err := h.door.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal(session)), []string{"alpha", "channel", "post"}); err != nil {
			t.Fatalf("%s was refused the declared gateway verb: %v", session, err)
		}
	}
}

func TestPluginMemoryVerbsRunAgainstTheFirstMemory(t *testing.T) {
	mem := useFakeMemory(t, &fakeMemory{nodes: make(map[string]memory.Node)})
	var received memory.Memory
	declared := memoryPlugin(func(lend plugin.MemoryLender) ([]command.FamilyNode, error) {
		run := func(ctx context.Context, _ command.Input) (contracts.Result, error) {
			return lend(ctx, func(m memory.Memory) (contracts.Result, error) {
				received = m
				return contracts.Result{}, nil
			})
		}
		return []command.FamilyNode{command.Family(mustName(t, "memory"), contracts.RoleOperator, command.Leaf(mustName(t, "probe"), contracts.EffectRead, run).Access(contracts.ResourceConnection))}, nil
	})
	reg := memoryRegistry(t)
	mountPlugins(t, reg, plugincmd.Needs{Plugins: []plugin.Plugin{declared}, Lend: memorylink.Lend(memorylink.NewLocal(clitext.NewMessages()))})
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
	useFakeMemory(t, &fakeMemory{nodes: make(map[string]memory.Node)})
	failing := func(context.Context, command.Input) (contracts.Result, error) {
		return contracts.Result{}, unexpectedNoticeError{cause: errors.New("store locked")}
	}
	declared := memoryPlugin(func(plugin.MemoryLender) ([]command.FamilyNode, error) {
		return []command.FamilyNode{command.Family(mustName(t, "memory"), contracts.RoleOperator, command.Leaf(mustName(t, "probe"), contracts.EffectRead, failing).Access(contracts.ResourceConnection))}, nil
	})
	reg := memoryRegistry(t)
	mountPlugins(t, reg, plugincmd.Needs{Plugins: []plugin.Plugin{declared}, Lend: memorylink.Lend(memorylink.NewLocal(clitext.NewMessages()))})
	_, err := reg.Dispatch(context.Background(), []string{"memory", "probe"})
	if err == nil {
		t.Fatal("the failing plugin verb returned no error")
	}
	if got := cli.Localize(clitext.NewMessages(), err, i18n.French).Error(); !strings.Contains(got, "erreur inattendue") {
		t.Fatalf("the failure reached the operator as %q, want the French unexpected notice", got)
	}
}

func buildRegistryWithConnectors(t *testing.T, warnings io.Writer, connectors []*connector.Connector, plugins []plugin.Plugin, commands plugincmd.Collected) (*cli.Registry, *hostEngines, error) {
	t.Helper()
	saved := plugin.Default
	t.Cleanup(func() { plugin.Default = saved })
	plugin.Default = plugin.Registry{}
	for index := range plugins {
		plugin.Default.Register(plugins[index])
	}
	ctx := t.Context()
	dir := t.TempDir()
	store := state.NewState(filepath.Join(dir, "state.json"))
	options := Options{Runtime: testRuntime(t), StatePath: filepath.Join(dir, "state.json"), DefaultCmd: "banyan", Language: i18n.English, Warnings: warnings, Connectors: connectors, GatewayCommands: commands}
	return buildTestRegistry(ctx, options, store, testApprovals(t), idleTable())
}
