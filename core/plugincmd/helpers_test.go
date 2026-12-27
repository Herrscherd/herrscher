package plugincmd_test

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/plugincmd"
)

var errUnreadableCommands = errors.New("commands cannot be read")

type quietGateway struct{}

func (quietGateway) Manifest() contracts.Manifest { return contracts.Manifest{} }

func (quietGateway) Post(context.Context, contracts.Conversation, string) (contracts.MessageID, error) {
	return "", nil
}

func (quietGateway) Reply(context.Context, contracts.Conversation, contracts.MessageID, string) (contracts.MessageID, error) {
	return "", nil
}

func (quietGateway) React(context.Context, contracts.Conversation, contracts.MessageID, string) error {
	return nil
}

func (quietGateway) Menu(context.Context, contracts.Conversation, contracts.MessageID, string, []contracts.Choice) error {
	return nil
}

type commandingGateway struct {
	quietGateway

	kind     string
	commands []contracts.Command
	failure  error
}

func (g commandingGateway) Manifest() contracts.Manifest {
	return contracts.Manifest{Kind: g.kind, Category: contracts.CategoryGateway}
}

func (g commandingGateway) Commands() ([]contracts.Command, error) {
	return g.commands, g.failure
}

func nameOf(t *testing.T, text string) contracts.Name {
	t.Helper()
	name, err := contracts.ParseName(text)
	if err != nil {
		t.Fatalf("name %q: %v", text, err)
	}
	return name
}

func answerRan(context.Context, contracts.Input) (contracts.Result, error) {
	return contracts.DataResult("ran"), nil
}

func readLeaf(t *testing.T, name string) contracts.LeafNode {
	t.Helper()
	return contracts.Leaf(nameOf(t, name), contracts.EffectRead, answerRan).Access(contracts.ResourceConnection)
}

func channelGateway(t *testing.T, kind string, leaves ...contracts.LeafNode) contracts.GatewaySet {
	t.Helper()
	return contracts.GatewaySet{Gateway: commandingGateway{kind: kind, commands: []contracts.Command{contracts.Group(nameOf(t, "channel"), leaves...)}}}
}

func memoryPlugin(factory contracts.MemoryCommands) contracts.Plugin {
	return contracts.Plugin{Manifest: contracts.Manifest{Kind: "memory-plugin", Category: contracts.CategoryOrchestrator}, MemoryCommands: factory}
}

func memoryPluginOf(families ...contracts.FamilyNode) contracts.Plugin {
	return memoryPlugin(func(contracts.MemoryLender) ([]contracts.FamilyNode, error) { return families, nil })
}

func nativeRegistry(t *testing.T) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	native := []contracts.TreeNode{
		contracts.Family(nameOf(t, "memory"), contracts.RoleViewer, readLeaf(t, "show")).Plugins(true),
		contracts.Family(nameOf(t, "closed"), contracts.RoleOperator, readLeaf(t, "probe")),
	}
	for _, node := range native {
		if err := reg.Mount(contracts.Native(), node); err != nil {
			t.Fatalf("mount native: %v", err)
		}
	}
	return reg
}

func requireNoRefusal(t *testing.T, refused []error) {
	t.Helper()
	if len(refused) != 0 {
		t.Fatalf("refused = %v, want none", refused)
	}
}

func requireOneRefusal[E error](t *testing.T, refused []error) E {
	t.Helper()
	var wanted E
	if len(refused) != 1 {
		t.Fatalf("refused = %v, want one refusal of type %T", refused, wanted)
	}
	refusal, typed := errors.AsType[E](refused[0])
	if !typed {
		t.Fatalf("refused = %v (%T), want type %T", refused[0], refused[0], wanted)
	}
	return refusal
}

func collectWithoutRefusal(t *testing.T, gateways ...contracts.GatewaySet) plugincmd.Collected {
	t.Helper()
	collected := plugincmd.Collect(gateways)
	requireNoRefusal(t, collected.Refused)
	return collected
}
