//go:build !windows

package host

import (
	"context"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorcmd"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/connectionview"
)

func TestAMountedConnectorLeafIsToolExactlyWhenItReadsOrProposes(t *testing.T) {
	specs := mountedDeskSpecs(t)
	want := map[string]bool{
		verbList: true, "log": true, "events": true,
		verbAdd: false, verbRemove: false, connectorcmd.VerbGrant: false, "usage": false, "prune": false,
		"proposals": false, "keep": false, "ignore": false,
		"put": false, "invite": false, "propose-put": true,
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

func TestConnectorLeavesAdmitTheirHoldersThroughTheHub(t *testing.T) {
	reg := mountedConnectorRegistry(t, deskOperations(&memoryRemote{}))
	st := authzState(t, []state.Session{{Name: "s1"}, {Name: "s2"}}, map[string]string{"chat:1": "viewer", "session:s2": "steward"})
	h := authzHubOver(t, st, reg)
	viewer := func() context.Context { return contracts.WithPrincipal(context.Background(), "chat:1") }
	session := func() context.Context { return authz.WithPrincipal(context.Background(), authz.SessionPrincipal("s1")) }
	steward := func() context.Context { return authz.WithPrincipal(context.Background(), authz.SessionPrincipal("s2")) }
	cases := []struct {
		name     string
		who      func() context.Context
		verb     string
		admitted bool
	}{
		{"a viewer lists", viewer, verbList, true},
		{"a session lists", session, verbList, true},
		{"a steward session lists", steward, verbList, true},
		{"a viewer puts", viewer, "put", false},
		{"a session grants", session, connectorcmd.VerbGrant, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := h.door.authorize(tc.who(), []string{deskFamily, tc.verb})
			if tc.admitted {
				if err != nil {
					t.Fatalf("%s %s: refused: %v", tc.name, tc.verb, err)
				}
				return
			}
			if _, refused := errors.AsType[*admission.DeniedError](err); !refused {
				t.Fatalf("%s %s: not an access refusal: %v", tc.name, tc.verb, err)
			}
		})
	}
}

func TestAddIsBoundToItsSignInAndWithdrawal(t *testing.T) {
	reg := mountedConnectorRegistry(t, deskOperations(&memoryRemote{}))
	want := connectors.SignInWait + connectors.WithdrawWait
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
	for _, verb := range []string{verbList, "log", connectorcmd.VerbGrant, verbRemove, "prune", "usage", "events", "put"} {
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
	store := state.NewState(t.TempDir() + "/state.json")
	wiring := connectorWiring{messages: clitext.NewMessages(), lang: testLanguage(), store: store}
	commands, err := connectorcmd.New(wiring.commandNeeds(wiring.family(connectionview.Service(t.TempDir(), store, clash))))
	if err == nil {
		err = cli.NewRegistry(clitext.NewMessages()).Mount(contracts.Native(), commands.Node())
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
	if err := reg.Index().Check(texts); err != nil {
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
	delete(texts[i18n.French], string(clitext.ConnectorHelpKey(verbList)))
	if err := reg.Index().Check(texts); err == nil || !strings.Contains(err.Error(), string(clitext.ConnectorHelpKey(verbList))) {
		t.Errorf("Check = %v, want a refusal naming %q", err, clitext.ConnectorHelpKey(verbList))
	}
}

func TestTheTitleOfAPutIsRequiredOnTheDirectAndTheProposedLeaf(t *testing.T) {
	specs := mountedDeskSpecs(t)
	for _, leaf := range []string{"put", "propose-put"} {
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

func deskTitleParam(specs []contracts.Spec, leaf string) (bool, bool) {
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
