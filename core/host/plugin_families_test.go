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

func memoryRegistry(t *testing.T) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountMemoryFamily(reg, clitext.NewMessages(), func() i18n.Language { return i18n.English }, nil, memorylink.NewLocal(clitext.NewMessages())); err != nil {
		t.Fatalf("mountMemoryFamily: %v", err)
	}
	return reg
}

func TestAPluginFamilyOutsideTheOpenFamiliesIsRefusedWithATypedError(t *testing.T) {
	reg := memoryRegistry(t)
	acme := contracts.Family(mustName(t, "acme"), contracts.RoleOperator, contracts.Leaf(mustName(t, "keyed"), contracts.EffectRead, noopRun).Access(contracts.ResourceConnection))
	err := mountPluginMemoryCommands(reg, clitext.NewMessages(), []contracts.Plugin{memoryPluginOf(acme)}, memorylink.NewLocal(clitext.NewMessages()))
	if _, typed := errors.AsType[*pluginMemoryFamilyError](err); !typed {
		t.Fatalf("err = %v, want a pluginMemoryFamilyError", err)
	}
	if reg.Contributed([]string{"acme", "keyed"}) {
		t.Fatal("a family outside the open families was mounted")
	}
}

func TestAPluginLeafInAnOpenFamilyIsAdmittedAndMounted(t *testing.T) {
	reg := memoryRegistry(t)
	probe := contracts.Family(mustName(t, "memory"), contracts.RoleOperator, contracts.Leaf(mustName(t, "probe"), contracts.EffectRead, noopRun).Access(contracts.ResourceConnection))
	if err := mountPluginMemoryCommands(reg, clitext.NewMessages(), []contracts.Plugin{memoryPluginOf(probe)}, memorylink.NewLocal(clitext.NewMessages())); err != nil {
		t.Fatalf("a leaf in the open memory family was refused: %v", err)
	}
	if !reg.Contributed([]string{"memory", "probe"}) {
		t.Fatal("the leaf in the open memory family is not mounted")
	}
}

func TestAPluginFamilyClaimingAClosedNativeFamilyIsRefusedWithATypedError(t *testing.T) {
	reg := cli.NewRegistry(clitext.NewMessages())
	closed := contracts.Family(mustName(t, "closed"), contracts.RoleOperator, contracts.Leaf(mustName(t, "probe"), contracts.EffectRead, noopRun).Access(contracts.ResourceConnection))
	if err := reg.Mount(contracts.Native(), closed); err != nil {
		t.Fatalf("mount native: %v", err)
	}
	plugin := contracts.Family(mustName(t, "closed"), contracts.RoleOperator, contracts.Leaf(mustName(t, "extra"), contracts.EffectRead, noopRun).Access(contracts.ResourceConnection))
	err := mountContributedFamilies(clitext.NewMessages(), reg, []ContributedFamily{{Kind: "closed", Node: plugin}})
	if _, typed := errors.AsType[*pluginKindReservedError](err); !typed {
		t.Fatalf("err = %v, want a pluginKindReservedError", err)
	}
	if reg.Contributed([]string{"closed", "extra"}) {
		t.Fatal("a plugin family under a closed native family was mounted")
	}
}

func TestAPluginWhoseFactoryFailsIsDroppedAloneWithARefusal(t *testing.T) {
	reg := memoryRegistry(t)
	broken := memoryPlugin(func(contracts.MemoryLender) ([]contracts.FamilyNode, error) {
		return nil, errors.New("factory failed")
	})
	healthy := memoryPluginOf(contracts.Family(mustName(t, "memory"), contracts.RoleOperator, contracts.Leaf(mustName(t, "probe"), contracts.EffectRead, noopRun).Access(contracts.ResourceConnection)))
	err := mountPluginMemoryCommands(reg, clitext.NewMessages(), []contracts.Plugin{broken, healthy}, memorylink.NewLocal(clitext.NewMessages()))
	if _, typed := errors.AsType[*pluginRefusedError](err); !typed {
		t.Fatalf("err = %v, want a pluginRefusedError", err)
	}
	if !reg.Contributed([]string{"memory", "probe"}) {
		t.Fatal("the healthy plugin was dropped together with the broken one")
	}
}

func TestTheMemoryLenderIsHandedToEveryFactory(t *testing.T) {
	reg := memoryRegistry(t)
	plugin := memoryPlugin(func(lend contracts.MemoryLender) ([]contracts.FamilyNode, error) {
		if lend == nil {
			return nil, errors.New("the factory received no lender")
		}
		return []contracts.FamilyNode{contracts.Family(mustName(t, "memory"), contracts.RoleOperator, contracts.Leaf(mustName(t, "probe"), contracts.EffectRead, noopRun).Access(contracts.ResourceConnection))}, nil
	})
	if err := mountPluginMemoryCommands(reg, clitext.NewMessages(), []contracts.Plugin{plugin}, memorylink.NewLocal(clitext.NewMessages())); err != nil {
		t.Fatalf("the factory did not mount its family: %v", err)
	}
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
	if err := mountPluginMemoryCommands(reg, clitext.NewMessages(), []contracts.Plugin{memoryPluginOf(approve)}, memorylink.NewLocal(clitext.NewMessages())); err != nil {
		t.Fatalf("mount plugin skill approve: %v", err)
	}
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
	families, err := CollectCommands([]contracts.GatewaySet{{Gateway: declaredVerbsGateway{kind: "memory", cmds: cmds}}})
	if err != nil {
		t.Fatalf("CollectCommands: %v", err)
	}
	if err := mountContributedFamilies(clitext.NewMessages(), reg, families); err != nil {
		t.Fatalf("a gateway of kind memory was refused: %v", err)
	}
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

type failingCommandsGateway struct {
	fakeGateway

	kind string
}

func (g failingCommandsGateway) Manifest() contracts.Manifest {
	return contracts.Manifest{Kind: g.kind, Category: contracts.CategoryGateway}
}

func (g failingCommandsGateway) Commands() ([]contracts.Command, error) {
	return nil, errors.New("commands cannot be read")
}

func pluginReadLeaf(t *testing.T, name string) contracts.Command {
	t.Helper()
	return contracts.Leaf(mustName(t, name), contracts.EffectRead, keyedRun).Access(contracts.ResourceConnection)
}

func TestAGatewayWhoseCommandsFailIsRefusedAloneAndTheOthersStillCollect(t *testing.T) {
	sets := []contracts.GatewaySet{
		{Gateway: failingCommandsGateway{kind: "broken"}},
		{Gateway: declaredVerbsGateway{kind: "healthy", cmds: []contracts.Command{pluginReadLeaf(t, "read")}}},
	}
	families, err := CollectCommands(sets)
	if _, typed := errors.AsType[*pluginRefusedError](err); !typed {
		t.Fatalf("err = %v, want a pluginRefusedError for the gateway whose commands fail", err)
	}
	if len(families) != 1 || families[0].Kind != "healthy" {
		t.Fatalf("families = %v, want only the healthy gateway", families)
	}
}

func TestAGatewayCommandsMountAsOneFamilyNamedByItsKindUnderThePluginRoot(t *testing.T) {
	sets := []contracts.GatewaySet{
		{Gateway: declaredVerbsGateway{kind: "fake", cmds: []contracts.Command{pluginReadLeaf(t, "read")}}},
	}
	families, err := CollectCommands(sets)
	if err != nil {
		t.Fatalf("CollectCommands: %v", err)
	}
	if len(families) != 1 || families[0].Kind != "fake" {
		t.Fatalf("families = %v, want one family named by its kind", families)
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := reg.Mount(contracts.PluginRoot(), families[0].Node); err != nil {
		t.Fatalf("Mount: %v", err)
	}
	if !reg.Contributed([]string{"fake", "read"}) {
		t.Fatal("the gateway's command is not mounted under its kind")
	}
}

func TestAGatewayVerbDeclaringItsAccessRunsForAStewardAndAnAgent(t *testing.T) {
	channel := mustName(t, "channel")
	post := contracts.Leaf(mustName(t, "post"), contracts.EffectRead, keyedRun).Access(contracts.ResourceFolder)
	gateway := declaredVerbsGateway{kind: "alpha", cmds: []contracts.Command{contracts.Group(channel, post)}}
	families, err := CollectCommands([]contracts.GatewaySet{{Gateway: gateway}})
	if err != nil {
		t.Fatalf("collect: %v", err)
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	for _, family := range families {
		if err := reg.Mount(contracts.PluginRoot(), family.Node); err != nil {
			t.Fatalf("mount: %v", err)
		}
	}
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "agent"}}, map[string]string{"session:revue": "steward"})
	h := testHub(t, &hub{messages: clitext.NewMessages(), warnings: io.Discard, st: st, reg: reg, live: make(map[string]liveSession)})
	for _, session := range []string{"revue", "agent"} {
		if _, err := h.authorize(authz.WithPrincipal(context.Background(), authz.SessionPrincipal(session)), []string{"alpha", "channel", "post"}); err != nil {
			t.Fatalf("%s was refused the declared gateway verb: %v", session, err)
		}
	}
}

func TestAGatewayVerbWithoutAccessCannotBeMounted(t *testing.T) {
	channel := mustName(t, "channel")
	read := contracts.Leaf(mustName(t, "read"), contracts.EffectRead, keyedRun)
	gateway := declaredVerbsGateway{kind: "alpha", cmds: []contracts.Command{contracts.Group(channel, read)}}
	families, err := CollectCommands([]contracts.GatewaySet{{Gateway: gateway}})
	if err != nil {
		t.Fatalf("collect: %v", err)
	}
	if len(families) != 1 {
		t.Fatalf("families = %v, want the gateway's one family", families)
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := reg.Mount(contracts.PluginRoot(), families[0].Node); !errors.Is(err, contracts.ErrPluginAccess) {
		t.Fatalf("mount = %v, want ErrPluginAccess", err)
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
	if err := mountPluginMemoryCommands(reg, clitext.NewMessages(), []contracts.Plugin{plugin}, memorylink.NewLocal(clitext.NewMessages())); err != nil {
		t.Fatalf("mountPluginMemoryCommands: %v", err)
	}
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
	if err := mountPluginMemoryCommands(reg, clitext.NewMessages(), []contracts.Plugin{plugin}, memorylink.NewLocal(clitext.NewMessages())); err != nil {
		t.Fatalf("mountPluginMemoryCommands: %v", err)
	}
	_, err := reg.Dispatch(context.Background(), []string{"memory", "probe"})
	if err == nil {
		t.Fatal("the failing plugin verb returned no error")
	}
	if got := cli.Localize(clitext.NewMessages(), err, i18n.French).Error(); !strings.Contains(got, "erreur inattendue") {
		t.Fatalf("the failure reached the operator as %q, want the French unexpected notice", got)
	}
}

func buildRegistryWithConnectors(t *testing.T, warnings io.Writer, connectors []*contracts.Connector, plugins []contracts.Plugin, extra []ContributedFamily) (*cli.Registry, hostDeps, error) {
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
	options := Options{Runtime: testRuntime(t), StatePath: filepath.Join(dir, "state.json"), DefaultCmd: "banyan", Language: i18n.English, Warnings: warnings, Connectors: connectors}
	return buildTestRegistry(ctx, options, store, sup, extra, testApprovals(t), newSessionTable(clitext.NewMessages(), nil, nil))
}
