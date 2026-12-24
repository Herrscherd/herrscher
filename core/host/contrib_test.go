package host

import (
	"context"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestContributedCommandDispatches(t *testing.T) {
	read := contracts.Leaf(mustName(t, "read"), contracts.EffectRead, func(context.Context, contracts.Input) (contracts.Result, error) {
		return contracts.DataResult("alpha"), nil
	}).Access(contracts.ResourceConnection)
	families, err := CollectCommands([]contracts.GatewaySet{
		{Gateway: declaredVerbsGateway{kind: "alpha", cmds: []contracts.Command{contracts.Group(mustName(t, "channel"), read)}}},
	})
	if err != nil {
		t.Fatalf("collect: %v", err)
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	if mountErr := mountContributedFamilies(clitext.NewMessages(), reg, families); mountErr != nil {
		t.Fatalf("mount: %v", mountErr)
	}
	out, err := dispatchText(context.Background(), reg, []string{"alpha", "channel", "read"})
	if err != nil {
		t.Fatalf("a contributed command must dispatch: %v", err)
	}
	if out != "alpha" {
		t.Fatalf("the plugin's handler must run, got %q", out)
	}
}

func TestSelfCollisionFailsByName(t *testing.T) {
	read := contracts.Leaf(mustName(t, "read"), contracts.EffectRead, keyedRun).Access(contracts.ResourceConnection)
	families, err := CollectCommands([]contracts.GatewaySet{
		{Gateway: declaredVerbsGateway{kind: "alpha", cmds: []contracts.Command{contracts.Group(mustName(t, "channel"), read), contracts.Group(mustName(t, "channel"), read)}}},
	})
	if err != nil {
		t.Fatalf("collect: %v", err)
	}
	err = mountContributedFamilies(clitext.NewMessages(), cli.NewRegistry(clitext.NewMessages()), families)
	if err == nil {
		t.Fatal("a duplicate path within one plugin must be refused")
	}
	if !strings.Contains(err.Error(), "alpha") || !strings.Contains(err.Error(), "channel read") {
		t.Fatalf("the error must name the plugin and the path: %v", err)
	}
}

func TestSamePathFromTwoPluginsBothLand(t *testing.T) {
	read := contracts.Leaf(mustName(t, "read"), contracts.EffectRead, keyedRun).Access(contracts.ResourceConnection)
	families, err := CollectCommands([]contracts.GatewaySet{
		{Gateway: declaredVerbsGateway{kind: "alpha", cmds: []contracts.Command{contracts.Group(mustName(t, "channel"), read)}}},
		{Gateway: declaredVerbsGateway{kind: "beta", cmds: []contracts.Command{contracts.Group(mustName(t, "channel"), read)}}},
	})
	if err != nil {
		t.Fatalf("two distinct plugins must not collide: %v", err)
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountContributedFamilies(clitext.NewMessages(), reg, families); err != nil {
		t.Fatalf("mount: %v", err)
	}
	if !reg.Contributed([]string{"alpha", "channel", "read"}) || !reg.Contributed([]string{"beta", "channel", "read"}) {
		t.Fatal("both plugins must land under their own kind")
	}
}

func TestNonContributorIsLeftAlone(t *testing.T) {
	families, err := CollectCommands([]contracts.GatewaySet{{Gateway: fakeGateway{}}})
	if err != nil {
		t.Fatalf("a plain gateway must be no trouble: %v", err)
	}
	if len(families) != 0 {
		t.Fatalf("a plain gateway contributes nothing, got %d families", len(families))
	}
}

func TestNilGatewayIsSkipped(t *testing.T) {
	if _, err := CollectCommands([]contracts.GatewaySet{{}}); err != nil {
		t.Fatalf("an empty set must be skipped, not fail: %v", err)
	}
}
