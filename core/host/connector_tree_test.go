//go:build !windows

package host

import (
	"context"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestAMountedConnectorLeafIsToolExactlyWhenItReadsOrProposes(t *testing.T) {
	specs := mountedDeskSpecs(t)
	want := map[string]bool{
		verbList: true, verbLog: true, "events": true,
		verbAdd: false, verbRemove: false, verbGrant: false, verbUsage: false, verbPrune: false,
		verbProposals: false, verbKeep: false, verbIgnore: false,
		"put": false, "invite": false, proposeVerbPrefix + "put": true,
	}
	seen := make(map[string]bool)
	for _, spec := range specs {
		if len(spec.Path) != 2 || spec.Path[0] != deskFamily {
			continue
		}
		expected, known := want[spec.Path[1]]
		if !known {
			t.Errorf("leaf %q is not in the expected set", spec.Path[1])
			continue
		}
		seen[spec.Path[1]] = true
		if spec.Tool != expected {
			t.Errorf("leaf %q has Tool %v, want %v", spec.Path[1], spec.Tool, expected)
		}
	}
	for verb := range want {
		if !seen[verb] {
			t.Errorf("leaf %q is missing from the mounted family", verb)
		}
	}
}

func TestConnectorVerdictsAreTheHubsDecisionsOnTheMountedTree(t *testing.T) {
	reg := mountedConnectorRegistry(t, deskOperations(&memoryRemote{}))
	holders := make(map[string]goldenHolder)
	for _, holder := range goldenHolders() {
		holders[holder.name] = holder
	}
	cases := []struct {
		verb, holder, want string
	}{
		{verbList, "anonymous", "ok"},
		{verbList, "viewer", "ok"},
		{"events", "viewer", "ok"},
		{"events", "agent-own", "ok"},
		{"put", "viewer", "refuse:needs-role"},
		{"put", "agent-own", "refuse:session-alone+escalable"},
		{verbAdd, "agent-own", "refuse:session-alone+escalable"},
		{verbGrant, "agent-own", "refuse:never-for-session"},
		{verbUsage, "anonymous", "ok"},
		{verbProposals, "anonymous", "ok"},
		{proposeVerbPrefix + "put", "agent-own", "ok"},
		{proposeVerbPrefix + "put", "viewer", "refuse:needs-role"},
	}
	for _, tc := range cases {
		holder, ok := holders[tc.holder]
		if !ok {
			t.Fatalf("unknown holder %q", tc.holder)
		}
		if got := goldenVerdict(reg, []string{deskFamily, tc.verb}, holder); got != tc.want {
			t.Errorf("%s %s = %s, want %s", tc.verb, tc.holder, got, tc.want)
		}
	}
}

func TestAddIsBoundToItsSignInAndWithdrawal(t *testing.T) {
	reg := mountedConnectorRegistry(t, deskOperations(&memoryRemote{}))
	want := connectorSignInWait + operatorWithdrawWait
	if bound := reg.DeclaredBound([]string{deskFamily, verbAdd}); bound != want {
		t.Errorf("add is bound to %v, want %v", bound, want)
	}
}

func TestOnlyAddSkipsTheDispatchReconcile(t *testing.T) {
	reg := mountedConnectorRegistry(t, deskOperations(&memoryRemote{}))
	addFacts, ok := reg.Index().Mounted([]string{deskFamily, verbAdd})
	if !ok || addFacts.Reconciled {
		t.Errorf("add must skip the reconcile, as master's add did (mounted %v, reconciled %v)", ok, addFacts.Reconciled)
	}
	for _, verb := range []string{verbList, verbLog, verbGrant, verbRemove, verbPrune, verbUsage, "events", "put"} {
		facts, ok := reg.Index().Mounted([]string{deskFamily, verb})
		if !ok || !facts.Reconciled {
			t.Errorf("%s must reconcile, as on master", verb)
		}
	}
}

func TestAnOperationNamedAsAHostVerbIsRefused(t *testing.T) {
	clash := contracts.NewConnector(
		deskFamily,
		[]contracts.ConnectorKind{{Name: "memory", Help: "desk.kind.memory"}},
		func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) (*memoryRemote, error) {
			return &memoryRemote{}, nil
		},
		contracts.NewOperation(contracts.OperationSpec{
			Resource: contracts.ResourceConnection, Name: verbList, Help: "desk.op.list", Effect: contracts.EffectRead,
		}, func(_ context.Context, _ *memoryRemote, _ contracts.OperationCall) (contracts.OperationOutput, error) {
			return contracts.OperationOutput{}, nil
		}),
	)
	verbs := newConnectorVerbs(newHostMessages(), clitext.NewMessages(), func() i18n.Language { return i18n.English }, state.NewState(t.TempDir()+"/state.json"), t.TempDir(), nil, clash)
	node, err := verbs.node()
	if err == nil {
		err = cli.NewRegistry(clitext.NewMessages()).Mount(contracts.Native(), node)
	}
	if err == nil || !strings.Contains(err.Error(), verbList) {
		t.Errorf("mounting a family whose operation is named %q = %v, want a refusal naming it", verbList, err)
	}
}

func TestAMountedConnectorPassesTheProductionKeyCheck(t *testing.T) {
	bare := contracts.NewConnector(deskFamily, []contracts.ConnectorKind{{Name: "memory", Help: "desk.kind.memory"}},
		func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) (*memoryRemote, error) {
			return &memoryRemote{}, nil
		})
	reg := mountedConnectorRegistry(t, bare)
	texts, err := clitext.LoadHostTexts()
	if err != nil {
		t.Fatal(err)
	}
	if err := reg.Index().Check(nil, texts); err != nil {
		t.Errorf("Check refuses a mounted connector's host verbs: %v", err)
	}
}

func TestAMountedVerbWithoutFrenchTextIsRefused(t *testing.T) {
	bare := contracts.NewConnector(deskFamily, []contracts.ConnectorKind{{Name: "memory", Help: "desk.kind.memory"}},
		func(context.Context, contracts.ConnectorConfig, contracts.ConnectorSecrets) (*memoryRemote, error) {
			return &memoryRemote{}, nil
		})
	reg := mountedConnectorRegistry(t, bare)
	texts, err := clitext.LoadHostTexts()
	if err != nil {
		t.Fatal(err)
	}
	delete(texts[i18n.French], string(clitext.CmdHelpConnectorList))
	if err := reg.Index().Check(nil, texts); err == nil || !strings.Contains(err.Error(), string(clitext.CmdHelpConnectorList)) {
		t.Errorf("Check = %v, want a refusal naming %q", err, clitext.CmdHelpConnectorList)
	}
}

func TestTheTitleOfAPutIsRequiredOnTheDirectAndTheProposedLeaf(t *testing.T) {
	specs := mountedDeskSpecs(t)
	for _, leaf := range []string{"put", proposeVerbPrefix + "put"} {
		found, required := deskTitleParam(specs, leaf)
		if !found {
			t.Errorf("%s has no title param", leaf)
		}
		if found && !required {
			t.Errorf("%s title is not required", leaf)
		}
	}
}

func mountedDeskSpecs(t *testing.T) []contracts.Spec {
	t.Helper()
	specs, err := mountedConnectorRegistry(t, deskOperations(&memoryRemote{})).Specs(i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	return specs
}

func deskTitleParam(specs []contracts.Spec, leaf string) (found, required bool) {
	for _, spec := range specs {
		if len(spec.Path) != 2 || spec.Path[0] != deskFamily || spec.Path[1] != leaf {
			continue
		}
		for _, param := range spec.Params {
			if param.Name == "title" {
				return true, param.Required
			}
		}
	}
	return false, false
}
