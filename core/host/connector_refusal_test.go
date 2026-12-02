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
	secretStore := connectorstest.New(t, "secret").Connector()
	ledger := connectorstest.New(t, "operator-post").Connector()
	transcripts := connectorstest.New(t, "transcript").Connector()
	agents := connectorstest.New(t, "agent").Connector()
	participants := connectorstest.New(t, "participant").Connector()
	good := connectorstest.New(t, "drive").Connector()
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	st := state.NewState(dir + "/state.json")
	sup := supervisor.NewSupervisor(ctx, "/nonexistent/herrscher", testRuntime(t), nil)
	options := Options{Runtime: testRuntime(t), StatePath: dir + "/state.json", DefaultCmd: "claude", Connectors: []*contracts.Connector{shadowing, secretStore, ledger, transcripts, agents, participants, good}}
	reg, deps, err := buildRegistry(ctx, Deps{}, options, st, sup, "", nil, newApprovalTable(io.Discard), newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil))
	if err != nil {
		t.Fatalf("buildRegistry = %v, want the daemon to start without the refused connectors", err)
	}
	families := reg.Families()
	for _, refused := range []string{"box", "secret", "operator-post", "transcript", "participant"} {
		if families[refused] {
			t.Errorf("family %q was registered, want it refused", refused)
		}
	}
	if !families["drive"] || deps.connectors.families["drive"] == nil || len(deps.connectors.families) != 1 {
		t.Fatalf("hosted families = %v, want drive alone", families)
	}
}

func TestAConnectorWhoseVerbIsTakenIsDroppedWhole(t *testing.T) {
	reg := cli.NewRegistry(clitext.NewMessages())
	taken := contracts.New("drive", "ls").Do(func(context.Context, contracts.Input) (contracts.Result, error) { return contracts.Result{}, nil })
	if err := addVerbs(reg, taken); err != nil {
		t.Fatal(err)
	}
	hosted := newConnectorHost(clitext.NewMessages(), fixedLanguage(i18n.English), nil, t.TempDir(), &noticeSlot{}, []*contracts.Connector{connectorstest.New(t, "drive").Connector()})
	hosted.register(reg)
	if len(hosted.families) != 0 {
		t.Fatalf("families = %v, want the clashing connector dropped", hosted.families)
	}
	specs, err := reg.Specs(i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(specs, func(spec cli.Spec) bool { return slices.Equal(spec.Path, []string{"drive", "read"}) }) {
		t.Fatal("a verb of the dropped connector was registered")
	}
}
