package host

import (
	"context"
	"io"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func renamed(t *testing.T, family string, edit func(spec *contracts.OperationSpec)) *contracts.Connector {
	t.Helper()
	declared := connectorstest.New(t, family).Connector()
	specs := declared.Operations()
	spec := specs[0]
	edit(&spec)
	return contracts.NewConnector(family, declared.Kinds(),
		func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) (struct{}, error) {
			return struct{}{}, nil
		},
		contracts.NewOperation(spec, func(context.Context, struct{}, contracts.OperationCall) (contracts.OperationOutput, error) {
			return contracts.OperationOutput{}, nil
		}))
}

func TestARefusedConnectorIsLeftOutAndTheDaemonStillStarts(t *testing.T) {
	shadowing := renamed(t, "box", func(spec *contracts.OperationSpec) { spec.Name = "grant" })
	ledger := connectorstest.New(t, "operator-post").Connector()
	transcripts := connectorstest.New(t, "transcript").Connector()
	agents := connectorstest.New(t, "agent").Connector()
	participants := connectorstest.New(t, "participant").Connector()
	good := connectorstest.New(t, "alpha").Connector()
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	st := state.NewState(dir + "/state.json")
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	options := Options{Runtime: testRuntime(t), StatePath: dir + "/state.json", DefaultCmd: "banyan", Connectors: []*contracts.Connector{shadowing, ledger, transcripts, agents, participants, good}}
	reg, deps, err := buildTestRegistry(ctx, options, st, sup, nil, newApprovalTableWithNoMountedLeaf(io.Discard), newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil))
	if err != nil {
		t.Fatalf("buildRegistry = %v, want the daemon to start without the refused connectors", err)
	}
	families := mountedFamilies(reg)
	for _, refused := range []string{"box", "operator-post", "transcript", "participant"} {
		if families[refused] {
			t.Errorf("family %q was registered, want it refused", refused)
		}
	}
	if !families["alpha"] || deps.connectors.families["alpha"] == nil || len(deps.connectors.families) != 1 {
		t.Fatalf("hosted families = %v, want alpha alone", families)
	}
}

func TestAConnectorWhoseVerbIsTakenIsDroppedWhole(t *testing.T) {
	reg := cli.NewRegistry(clitext.NewMessages())
	taken := contracts.Family(mustName(t, "alpha"), contracts.RoleOperator, contracts.Leaf(mustName(t, "ls"), contracts.EffectWrite, noopRun))
	if err := reg.Mount(contracts.Native(), taken); err != nil {
		t.Fatal(err)
	}
	hosted := newConnectorHost(clitext.NewMessages(), clitext.NewMessages(), fixedLanguage(i18n.English), nil, t.TempDir(), &noticeSlot{}, []*contracts.Connector{connectorstest.New(t, "alpha").Connector(), connectorstest.New(t, "beta").Connector()})
	hosted.register(reg)
	if want := []string{"beta"}; !slices.Equal(hosted.familyNames(), want) {
		t.Fatalf("families = %v, want the clashing connector dropped and %v kept", hosted.familyNames(), want)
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
