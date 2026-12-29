package connectioncmd

import (
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
)

type leafFacts struct {
	verb         string
	role         contracts.Role
	sessions     command.SessionAccess
	effect       contracts.Effect
	resource     contracts.Resource
	reachesAll   bool
	sessionParam string
	params       []string
}

func TestTheLeavesDeclareTheirFacts(t *testing.T) {
	const operator, member, never = contracts.RoleOperator, contracts.RoleMember, command.SessionNever
	want := []leafFacts{
		{verb: verbList, role: operator, sessions: never, effect: contracts.EffectRead, reachesAll: true, params: []string{paramShared}},
		{verb: verbLog, role: operator, sessions: never, effect: contracts.EffectRead, params: []string{paramRef, paramLimit, paramGroup}},
		{verb: verbAdd, role: operator, sessions: never, effect: contracts.EffectWrite, resource: resource, params: []string{paramRef, paramOwner, paramDefault, paramToken, paramSubscription}},
		{verb: verbRemove, role: operator, sessions: never, effect: contracts.EffectWrite, resource: resource, params: []string{paramRef}},
		{verb: verbRevoke, role: operator, sessions: never, effect: contracts.EffectWrite, resource: resource, sessionParam: paramSession, params: []string{paramRef, paramSession}},
		{verb: verbDefault, role: member, sessions: never, effect: contracts.EffectWrite, resource: resource, params: []string{paramRef}},
		{verb: verbMove, role: member, sessions: never, effect: contracts.EffectWrite, resource: resource, params: []string{paramTo}},
		{verb: verbShare, role: member, sessions: never, effect: contracts.EffectWrite, resource: resource, params: []string{paramAccess}},
		{verb: verbUnshare, role: member, sessions: never, effect: contracts.EffectWrite, resource: resource},
		{verb: verbRequest, role: member, sessions: command.SessionAll, effect: contracts.EffectSend, resource: resource, params: []string{paramRef, paramAccess}},
	}
	d := newDesk(t)
	for _, leaf := range want {
		d.requireFacts(leaf)
	}
}

func (d *desk) requireFacts(leaf leafFacts) {
	d.t.Helper()
	reg, path := d.registry(), []string{FamilyName, leaf.verb}
	facts, ok := reg.Index().Mounted(path)
	if !ok {
		d.t.Fatalf("connection %s is not mounted", leaf.verb)
	}
	if facts.Role != leaf.role || facts.Sessions != leaf.sessions || facts.Stewards != command.SessionNever {
		d.t.Errorf("connection %s: role %v, sessions %v, stewards %v; want %v, %v, never", leaf.verb, facts.Role, facts.Sessions, facts.Stewards, leaf.role, leaf.sessions)
	}
	if facts.Effect != leaf.effect || facts.Resource != leaf.resource || facts.SessionParam != leaf.sessionParam {
		d.t.Errorf("connection %s: effect %v, resource %q, session param %q; want %v, %q, %q", leaf.verb, facts.Effect, facts.Resource, facts.SessionParam, leaf.effect, leaf.resource, leaf.sessionParam)
	}
	if facts.Reach.All() != leaf.reachesAll {
		d.t.Errorf("connection %s: reach %v, want every interface: %v", leaf.verb, facts.Reach, leaf.reachesAll)
	}
	if !facts.Announced || facts.Plugins || facts.StateLocked || facts.Daemon != command.DaemonNone || facts.Self {
		d.t.Errorf("connection %s: announced %v, plugins %v, daemon %v, self %v; want announced, no plugins, no daemon, not self", leaf.verb, facts.Announced, facts.Plugins, facts.Daemon, facts.Self)
	}
	var params []string
	for _, param := range facts.Params {
		params = append(params, param.Name)
		if param.Required {
			d.t.Errorf("connection %s: param %s is required, want every one optional", leaf.verb, param.Name)
		}
	}
	if !slices.Equal(params, leaf.params) {
		d.t.Errorf("connection %s: params %v, want %v", leaf.verb, params, leaf.params)
	}
	if bound := reg.DeclaredBound(path); bound != command.DefaultBound {
		d.t.Errorf("connection %s: bound %v, want the default %v: its own work is local", leaf.verb, bound, command.DefaultBound)
	}
}
