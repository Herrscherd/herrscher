package host

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
)

func TestAMountedConnectorLeafIsToolExactlyWhenItReadsOrProposes(t *testing.T) {
	connector := deskOperations(&memoryRemote{})
	reg := mountedConnectorRegistry(t, connector)
	specs, err := reg.Specs(i18n.English)
	if err != nil && !errors.Is(err, clitext.ErrUndeclaredKey) {
		t.Fatal(err)
	}
	want := expectedToolByVerb(t, connector)
	seen := make(map[string]bool)
	for _, spec := range specs {
		if len(spec.Path) != 2 || spec.Path[0] != connector.Family() {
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

func expectedToolByVerb(t *testing.T, connector *contracts.Connector) map[string]bool {
	t.Helper()
	want := map[string]bool{
		verbList: true, verbLog: true,
		verbAdd: false, verbRemove: false, verbGrant: false, verbUsage: false,
		verbPrune: false, verbProposals: false, verbKeep: false, verbIgnore: false,
	}
	exercisesReadOp, exercisesProposal := false, false
	for _, op := range connector.Operations() {
		want[op.Name] = op.Effect == contracts.EffectRead
		exercisesReadOp = exercisesReadOp || op.Effect == contracts.EffectRead
		if op.Proposable {
			want[proposeVerbPrefix+op.Name] = true
			exercisesProposal = true
		}
	}
	if !exercisesReadOp || !exercisesProposal {
		t.Fatal("the fixture must declare a read operation and a proposable one")
	}
	return want
}

func TestConnectorToolIsSetByReadOrProposal(t *testing.T) {
	cases := []struct {
		effect   contracts.Effect
		proposal bool
		want     bool
	}{
		{contracts.EffectRead, false, true},
		{contracts.EffectRead, true, true},
		{contracts.EffectWrite, true, true},
		{contracts.EffectWrite, false, false},
		{contracts.EffectSend, false, false},
		{contracts.EffectAdmin, false, false},
	}
	for _, tc := range cases {
		if got := connectorTool(tc.effect, tc.proposal); got != tc.want {
			t.Errorf("connectorTool(%v, proposal %v) = %v, want %v", tc.effect, tc.proposal, got, tc.want)
		}
	}
}

func TestConnectorEffectsAndHostVerbsMapToTheirAuthzClass(t *testing.T) {
	effects := map[contracts.Effect]authz.ConnectorClass{
		contracts.EffectRead:  authz.ConnectorRead,
		contracts.EffectWrite: authz.ConnectorAsk,
		contracts.EffectSend:  authz.ConnectorSend,
		contracts.EffectAdmin: authz.ConnectorOperatorOnly,
	}
	for effect, want := range effects {
		if got := effectClass(effect); got != want {
			t.Errorf("effectClass(%v) = %v, want %v", effect, got, want)
		}
	}
	verbs := map[string]authz.ConnectorClass{
		verbList:    authz.ConnectorRead,
		verbLog:     authz.ConnectorRead,
		verbAdd:     authz.ConnectorAsk,
		verbRemove:  authz.ConnectorAsk,
		verbPropose: authz.ConnectorPropose,
		verbGrant:   authz.ConnectorOperatorOnly,
		verbUsage:   authz.ConnectorOperatorOnly,
	}
	for verb, want := range verbs {
		if got := hostVerbClass(verb); got != want {
			t.Errorf("hostVerbClass(%q) = %v, want %v", verb, got, want)
		}
	}
}

func TestEachConnectorClassGatesItsRoleAndSessions(t *testing.T) {
	cases := map[authz.ConnectorClass]connectorGate{
		authz.NotConnector:          {contracts.RoleOperator, contracts.SessionNever, contracts.SessionNever},
		authz.ConnectorRead:         {contracts.RoleViewer, contracts.SessionReads, contracts.SessionAll},
		authz.ConnectorPropose:      {contracts.RoleOperator, contracts.SessionAll, contracts.SessionAll},
		authz.ConnectorSend:         {contracts.RoleOperator, contracts.SessionAll, contracts.SessionAll},
		authz.ConnectorAsk:          {contracts.RoleOperator, contracts.SessionAsks, contracts.SessionAsks},
		authz.ConnectorOperatorOnly: {contracts.RoleOperator, contracts.SessionNever, contracts.SessionNever},
	}
	for class, want := range cases {
		if got := gateOf(class); got != want {
			t.Errorf("gateOf(%v) = %+v, want %+v", class, got, want)
		}
	}
}
