package host

import (
	"context"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/connectionview"
)

func renamed(t *testing.T, family string, edit func(spec *connector.OperationSpec)) *connector.Connector {
	t.Helper()
	declared := connectorstest.New(t, family).Connector()
	specs := declared.Operations()
	spec := specs[0]
	edit(&spec)
	return connector.New(family, declared.Kinds(),
		func(context.Context, connector.Config, connector.Secrets) (struct{}, error) {
			return struct{}{}, nil
		},
		connector.NewOperation(spec, func(context.Context, struct{}, connector.OperationCall) (connector.OperationOutput, error) {
			return connector.OperationOutput{}, nil
		}))
}

func TestARefusedConnectorIsLeftOutAndTheDaemonStillStarts(t *testing.T) {
	shadowing := renamed(t, "box", func(spec *connector.OperationSpec) { spec.Name = "grant" })
	ledger := connectorstest.New(t, "operator-post").Connector()
	transcripts := connectorstest.New(t, "transcript").Connector()
	agents := connectorstest.New(t, "agent").Connector()
	participants := connectorstest.New(t, "participant").Connector()
	good := connectorstest.New(t, "alpha").Connector()
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	st := state.NewState(dir + "/state.json")
	options := Options{Runtime: testRuntime(t), StatePath: dir + "/state.json", DefaultCmd: "banyan", Connectors: []*connector.Connector{shadowing, ledger, transcripts, agents, participants, good}}
	reg, deps, err := buildTestRegistry(ctx, options, st, testApprovals(t), idleTable())
	if err != nil {
		t.Fatalf("buildRegistry = %v, want the daemon to start without the refused connectors", err)
	}
	families := mountedFamilies(reg)
	for _, refused := range []string{"box", "operator-post", "transcript", "participant"} {
		if families[refused] {
			t.Errorf("family %q was registered, want it refused", refused)
		}
	}
	if !families["alpha"] || !deps.connectors.commands.Has("alpha") || !slices.Equal(deps.connectors.families.Names(), []string{"alpha"}) {
		t.Fatalf("hosted families = %v, want alpha alone", families)
	}
}

func TestAConnectorWhoseVerbIsTakenIsDroppedWhole(t *testing.T) {
	reg := cli.NewRegistry(clitext.NewMessages())
	taken := command.Family(mustName(t, "alpha"), contracts.RoleOperator, command.Leaf(mustName(t, "ls"), contracts.EffectWrite, noopRun))
	if err := reg.Mount(command.Native(), taken); err != nil {
		t.Fatal(err)
	}
	carried := mountConnectors(reg, nil, connectionview.Services(t.TempDir(), nil, []*connector.Connector{connectorstest.New(t, "alpha").Connector(), connectorstest.New(t, "beta").Connector()}))
	if want := []string{"beta"}; !slices.Equal(carried.families.Names(), want) {
		t.Fatalf("families = %v, want the clashing connector dropped and %v kept", carried.families.Names(), want)
	}
	_, _, dropped := reg.Index().Resolve([]string{"alpha", "read"})
	if dropped {
		t.Fatal("a verb of the dropped connector was registered")
	}
	_, _, kept := reg.Index().Resolve([]string{"beta", "read"})
	if !kept {
		t.Fatal("a verb of the kept connector was not registered")
	}
}
