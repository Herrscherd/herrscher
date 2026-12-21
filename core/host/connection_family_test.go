package host

import (
	"context"
	"fmt"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type connectionDecision struct {
	verb                                    string
	owner, operator, member, agent, steward bool
}

func connectionDecisions() []connectionDecision {
	return []connectionDecision{
		{verb: "list", owner: true, operator: true},
		{verb: "log", owner: true, operator: true},
		{verb: "add", owner: true, operator: true},
		{verb: "remove", owner: true, operator: true},
		{verb: "revoke", owner: true, operator: true},
		{verb: "default", owner: true, operator: true, member: true},
		{verb: "move", owner: true, operator: true, member: true},
		{verb: "share", owner: true, operator: true, member: true},
		{verb: "unshare", owner: true, operator: true, member: true},
		{verb: "request", owner: true, operator: true, member: true, agent: true},
	}
}

func TestTheConnectionFamilyAdmitsOnlyTheRolesItsLeavesGive(t *testing.T) {
	reg := productionRegistry(t)
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "lead"}}, map[string]string{
		"chat:owner":                 "owner",
		"chat:operator":              "operator",
		"chat:member":                "member",
		"chat:viewer":                "viewer",
		authz.SessionPrefix + "lead": "steward",
	})
	h := authzHubOver(t, st, reg)
	principals := []struct {
		name    string
		context func() context.Context
		granted func(connectionDecision) bool
	}{
		{"owner", humanContext("chat:owner"), func(d connectionDecision) bool { return d.owner }},
		{"operator", humanContext("chat:operator"), func(d connectionDecision) bool { return d.operator }},
		{"member", humanContext("chat:member"), func(d connectionDecision) bool { return d.member }},
		{"viewer", humanContext("chat:viewer"), func(connectionDecision) bool { return false }},
		{"agent", sessionContext("revue"), func(d connectionDecision) bool { return d.agent }},
		{"steward", sessionContext("lead"), func(d connectionDecision) bool { return d.steward }},
	}
	for _, decision := range connectionDecisions() {
		for _, principal := range principals {
			_, err := h.authorize(principal.context(), []string{nsConnection, decision.verb})
			if admitted := err == nil; admitted != principal.granted(decision) {
				t.Errorf("%s running connection %s: admitted = %v (%v), want %v", principal.name, decision.verb, admitted, err, principal.granted(decision))
			}
		}
	}
}

func humanContext(principal string) func() context.Context {
	return func() context.Context { return contracts.WithPrincipal(context.Background(), principal) }
}

func sessionContext(session string) func() context.Context {
	return func() context.Context { return withSessionPrincipal(context.Background(), session) }
}

func addConnectionFamilyForTest(reg *cli.Registry, messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State, catalog connectionCatalog, relay *relayHub) error {
	return mountConnectionFamily(reg, connectionFamily{messages: messages, cliMessages: cliMessages, lang: lang, store: store, catalog: catalog, relay: relay, secrets: consoleSecrets(), tokens: defaultConnectionTokens()})
}

func TestTheAgentBlockPromisesConnectionRequestAndNothingElseOfTheFamily(t *testing.T) {
	reg := productionRegistry(t)
	specs, err := reg.Specs(i18n.English)
	if err != nil {
		t.Fatal(err)
	}
	pair := CapabilityEnvPair(specs, func(path []string) authz.Verb { return reg.Index().Verb(path) }, nil)
	if !strings.Contains(pair, "connection: request") {
		t.Fatalf("the agent block does not promise connection request: %s", pair)
	}
	for _, refused := range []string{"connection: list", "connection: add", "connection: share"} {
		if strings.Contains(pair, refused) {
			t.Fatalf("the agent block promises %q, which an agent may not run: %s", refused, pair)
		}
	}
}

type connectionLeafFacts struct {
	verb       string
	role       contracts.Role
	sessions   contracts.SessionAccess
	effect     contracts.Effect
	resource   contracts.Resource
	reach      contracts.UIReach
	sessionPar string
	params     []string
}

func TestTheConnectionLeavesDeclareTheirFacts(t *testing.T) {
	reg := productionRegistry(t)
	want := []connectionLeafFacts{
		{verb: "list", role: contracts.RoleOperator, sessions: contracts.SessionNever, effect: contracts.EffectRead, reach: contracts.UIReachAll(), params: []string{connSharedParam}},
		{verb: "log", role: contracts.RoleOperator, sessions: contracts.SessionNever, effect: contracts.EffectRead, params: []string{connRefParam, connLimitParam, connGroupParam}},
		{verb: "add", role: contracts.RoleOperator, sessions: contracts.SessionNever, effect: contracts.EffectWrite, resource: connectionResource, params: []string{connRefParam, connOwnerParam, connDefaultParam, connTokenParam, connSubscriptionParam}},
		{verb: "remove", role: contracts.RoleOperator, sessions: contracts.SessionNever, effect: contracts.EffectWrite, resource: connectionResource, params: []string{connRefParam}},
		{verb: "revoke", role: contracts.RoleOperator, sessions: contracts.SessionNever, effect: contracts.EffectWrite, resource: connectionResource, sessionPar: connSessionParam, params: []string{connRefParam, connSessionParam}},
		{verb: "default", role: contracts.RoleMember, sessions: contracts.SessionNever, effect: contracts.EffectWrite, resource: connectionResource, params: []string{connRefParam}},
		{verb: "move", role: contracts.RoleMember, sessions: contracts.SessionNever, effect: contracts.EffectWrite, resource: connectionResource, params: []string{orgToParam}},
		{verb: "share", role: contracts.RoleMember, sessions: contracts.SessionNever, effect: contracts.EffectWrite, resource: connectionResource, params: []string{connAccessParam}},
		{verb: "unshare", role: contracts.RoleMember, sessions: contracts.SessionNever, effect: contracts.EffectWrite, resource: connectionResource},
		{verb: "request", role: contracts.RoleMember, sessions: contracts.SessionAll, effect: contracts.EffectSend, resource: connectionResource, params: []string{connRefParam, connAccessParam}},
	}
	for _, leaf := range want {
		checkConnectionLeafFacts(t, reg, leaf)
	}
}

func checkConnectionLeafFacts(t *testing.T, reg *cli.Registry, leaf connectionLeafFacts) {
	t.Helper()
	path := []string{nsConnection, leaf.verb}
	facts, ok := reg.Index().Mounted(path)
	if !ok {
		t.Fatalf("connection %s is not mounted in the tree", leaf.verb)
	}
	if facts.Role != leaf.role || facts.Sessions != leaf.sessions || facts.Stewards != contracts.SessionNever {
		t.Errorf("connection %s: role %v, sessions %v, stewards %v; want %v, %v, never", leaf.verb, facts.Role, facts.Sessions, facts.Stewards, leaf.role, leaf.sessions)
	}
	if facts.Effect != leaf.effect || facts.Resource != leaf.resource || fmt.Sprint(facts.Reach) != fmt.Sprint(leaf.reach) {
		t.Errorf("connection %s: effect %v, resource %q, reach %v; want %v, %q, %v", leaf.verb, facts.Effect, facts.Resource, facts.Reach, leaf.effect, leaf.resource, leaf.reach)
	}
	if facts.SessionParam != leaf.sessionPar {
		t.Errorf("connection %s: session param %q, want %q", leaf.verb, facts.SessionParam, leaf.sessionPar)
	}
	if !facts.Announced || facts.Plugins || facts.StateLocked || facts.Daemon != contracts.DaemonNone || facts.Self {
		t.Errorf("connection %s: announced %v, plugins %v, daemon %v, self %v; want announced, no plugins, no daemon, not self", leaf.verb, facts.Announced, facts.Plugins, facts.Daemon, facts.Self)
	}
	if names := paramNames(facts.Params); fmt.Sprint(names) != fmt.Sprint(leaf.params) {
		t.Errorf("connection %s: params %v, want %v", leaf.verb, names, leaf.params)
	}
	for _, param := range facts.Params {
		if param.Required {
			t.Errorf("connection %s: param %s is required, want every connection param optional", leaf.verb, param.Name)
		}
	}
	if bound := reg.DeclaredBound(path); bound != contracts.DefaultBound {
		t.Errorf("connection %s: bound %v, want the default %v: its own work is local", leaf.verb, bound, contracts.DefaultBound)
	}
}

func paramNames(params []contracts.Param) []string {
	var names []string
	for _, param := range params {
		names = append(names, param.Name)
	}
	return names
}

func TestNoConnectionVerbIsListedInAnAuthzList(t *testing.T) {
	for _, path := range authz.LegacyPaths() {
		if len(path) > 0 && path[0] == nsConnection {
			t.Errorf("the authz list still names %q: its facts come from the tree", strings.Join(path, " "))
		}
	}
}
