package plugincmd_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/plugincmd"
)

func TestContributedCommandDispatches(t *testing.T) {
	reg := nativeRegistry(t)
	collected := collectWithoutRefusal(t, channelGateway(t, "alpha", readLeaf(t, "read")))
	requireNoRefusal(t, plugincmd.Mount(reg, plugincmd.Needs{Gateways: collected}))
	result, err := reg.Dispatch(t.Context(), []string{"alpha", "channel", "read"})
	if err != nil {
		t.Fatalf("a contributed command must dispatch: %v", err)
	}
	out, err := cli.Render(clitext.NewMessages(), result, nil, false, i18n.English)
	if err != nil || out != "ran" {
		t.Fatalf("the plugin's handler must run, got %q, %v", out, err)
	}
}

func TestSelfCollisionFailsByName(t *testing.T) {
	collected := collectWithoutRefusal(t, channelGateway(t, "alpha", readLeaf(t, "read"), readLeaf(t, "read")))
	refusal := requireOneRefusal[*plugincmd.RefusedError](t, plugincmd.Mount(nativeRegistry(t), plugincmd.Needs{Gateways: collected}))
	if text := refusal.Error(); !strings.Contains(text, "alpha") || !strings.Contains(text, "channel read") {
		t.Fatalf("the error must name the plugin and the path: %v", refusal)
	}
}

func TestSamePathFromTwoPluginsBothLand(t *testing.T) {
	reg := nativeRegistry(t)
	collected := collectWithoutRefusal(t, channelGateway(t, "alpha", readLeaf(t, "read")), channelGateway(t, "beta", readLeaf(t, "read")))
	requireNoRefusal(t, plugincmd.Mount(reg, plugincmd.Needs{Gateways: collected}))
	if !reg.Contributed([]string{"alpha", "channel", "read"}) || !reg.Contributed([]string{"beta", "channel", "read"}) {
		t.Fatal("both plugins must land under their own kind")
	}
}

func TestAGatewayCommandsMountAsOneFamilyNamedByItsKindUnderThePluginRoot(t *testing.T) {
	reg := nativeRegistry(t)
	collected := collectWithoutRefusal(t, plugin.GatewaySet{Gateway: commandingGateway{kind: "fake", commands: []command.Command{readLeaf(t, "read")}}})
	if len(collected.Families) != 1 || collected.Families[0].Kind != "fake" {
		t.Fatalf("families = %v, want one family named by its kind", collected.Families)
	}
	requireNoRefusal(t, plugincmd.Mount(reg, plugincmd.Needs{Gateways: collected}))
	if !reg.Contributed([]string{"fake", "read"}) {
		t.Fatal("the gateway's command is not mounted under its kind")
	}
}

func TestAGatewayVerbWithoutAccessCannotBeMounted(t *testing.T) {
	bare := command.Leaf(nameOf(t, "read"), contracts.EffectRead, answerRan)
	collected := collectWithoutRefusal(t, channelGateway(t, "alpha", bare))
	refusal := requireOneRefusal[*plugincmd.RefusedError](t, plugincmd.Mount(nativeRegistry(t), plugincmd.Needs{Gateways: collected}))
	if !errors.Is(refusal, command.ErrPluginAccess) {
		t.Fatalf("mount = %v, want ErrPluginAccess", refusal)
	}
}

func TestAPluginFamilyClaimingAClosedNativeFamilyIsRefusedWithATypedError(t *testing.T) {
	reg := nativeRegistry(t)
	collected := collectWithoutRefusal(t, plugin.GatewaySet{Gateway: commandingGateway{kind: "closed", commands: []command.Command{readLeaf(t, "extra")}}})
	refusal := requireOneRefusal[*plugincmd.KindReservedError](t, plugincmd.Mount(reg, plugincmd.Needs{Gateways: collected}))
	if refusal.Kind != "closed" {
		t.Fatalf("refusal = %v, want the kind closed", refusal)
	}
	if reg.Contributed([]string{"closed", "extra"}) {
		t.Fatal("a plugin family under a closed native family was mounted")
	}
}

func TestAGatewayWhoseKindIsAConnectorFamilyIsSetAsideAndTheOthersMount(t *testing.T) {
	reg := nativeRegistry(t)
	collected := collectWithoutRefusal(t, channelGateway(t, "alpha", readLeaf(t, "read")), channelGateway(t, "beta", readLeaf(t, "read")))
	refusal := requireOneRefusal[*plugincmd.KindClaimedError](t, plugincmd.Mount(reg, plugincmd.Needs{Gateways: collected, ConnectorFamilies: []string{"alpha"}}))
	if refusal.Kind != "alpha" {
		t.Fatalf("refusal = %v, want the kind alpha", refusal)
	}
	if reg.Contributed([]string{"alpha", "channel", "read"}) || !reg.Contributed([]string{"beta", "channel", "read"}) {
		t.Fatal("want alpha left to its connector and beta mounted")
	}
}

func TestAPluginFamilyOutsideTheOpenFamiliesIsRefusedWithATypedError(t *testing.T) {
	reg := nativeRegistry(t)
	acme := command.Family(nameOf(t, "acme"), contracts.RoleOperator, readLeaf(t, "keyed"))
	refusal := requireOneRefusal[*plugincmd.MemoryFamilyError](t, plugincmd.Mount(reg, plugincmd.Needs{Plugins: []plugin.Plugin{memoryPluginOf(acme)}}))
	if !strings.HasPrefix(refusal.Path, "acme") || strings.Join(refusal.Families, " ") != "memory" {
		t.Fatalf("refusal = %+v, want the path under acme and the open family memory", refusal)
	}
	if reg.Contributed([]string{"acme", "keyed"}) {
		t.Fatal("a family outside the open families was mounted")
	}
}

func TestAPluginLeafInAnOpenFamilyIsAdmittedAndMounted(t *testing.T) {
	reg := nativeRegistry(t)
	probe := command.Family(nameOf(t, "memory"), contracts.RoleOperator, readLeaf(t, "probe"))
	requireNoRefusal(t, plugincmd.Mount(reg, plugincmd.Needs{Plugins: []plugin.Plugin{{}, memoryPluginOf(probe)}}))
	if !reg.Contributed([]string{"memory", "probe"}) {
		t.Fatal("the leaf in the open memory family is not mounted")
	}
}

func TestAPluginWhoseFactoryFailsIsDroppedAloneWithARefusal(t *testing.T) {
	reg := nativeRegistry(t)
	broken := memoryPlugin(func(plugin.MemoryLender) ([]command.FamilyNode, error) {
		return nil, errUnreadableCommands
	})
	healthy := memoryPluginOf(command.Family(nameOf(t, "memory"), contracts.RoleOperator, readLeaf(t, "probe")))
	refusal := requireOneRefusal[*plugincmd.RefusedError](t, plugincmd.Mount(reg, plugincmd.Needs{Plugins: []plugin.Plugin{broken, healthy}}))
	if refusal.Kind != "memory-plugin" || !errors.Is(refusal, errUnreadableCommands) {
		t.Fatalf("refusal = %v, want the plugin memory-plugin and its cause", refusal)
	}
	if !reg.Contributed([]string{"memory", "probe"}) {
		t.Fatal("the healthy plugin was dropped together with the broken one")
	}
}

func TestTheMemoryLenderIsHandedToEveryFactory(t *testing.T) {
	lent := 0
	lend := func(context.Context, func(memory.Memory) (contracts.Result, error)) (contracts.Result, error) {
		lent++
		return contracts.Result{}, nil
	}
	borrowing := memoryPlugin(func(given plugin.MemoryLender) ([]command.FamilyNode, error) {
		_, err := given(t.Context(), nil)
		return nil, err
	})
	requireNoRefusal(t, plugincmd.Mount(nativeRegistry(t), plugincmd.Needs{Plugins: []plugin.Plugin{borrowing, borrowing}, Lend: lend}))
	if lent != 2 {
		t.Fatalf("the lender served %d factories, want 2", lent)
	}
}

func TestTheRefusalsOfTheGatewaysComeFirstThenTheMemoryOnes(t *testing.T) {
	broken := memoryPlugin(func(plugin.MemoryLender) ([]command.FamilyNode, error) {
		return nil, errUnreadableCommands
	})
	collected := plugincmd.Collect([]plugin.GatewaySet{
		channelGateway(t, "alpha", readLeaf(t, "read")),
		{Gateway: commandingGateway{kind: "broken", failure: errUnreadableCommands}},
	})
	refused := plugincmd.Mount(nativeRegistry(t), plugincmd.Needs{Gateways: collected, Plugins: []plugin.Plugin{broken}, ConnectorFamilies: []string{"alpha"}})
	texts := make([]string, 0, len(refused))
	for _, refusal := range refused {
		texts = append(texts, refusal.Error())
	}
	want := `plugin "broken" refused: commands cannot be read
plugin "memory-plugin" refused: commands cannot be read
plugin kind "alpha" is the family of a connector`
	if got := strings.Join(texts, "\n"); got != want {
		t.Fatalf("refusals:\n%s\nwant:\n%s", got, want)
	}
}
