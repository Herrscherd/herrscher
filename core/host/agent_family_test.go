package host

import (
	"fmt"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
)

type agentLeafFacts struct {
	verb     string
	role     contracts.Role
	sessions contracts.SessionAccess
	effect   contracts.Effect
	resource string
	params   string
}

func TestAgentFamilyLeavesAreDeclaredInTheTree(t *testing.T) {
	reg := realRegistry(t)
	const (
		name  = "name*"
		value = "value*"
	)
	want := []agentLeafFacts{
		{verb: "create", role: contracts.RoleOperator, sessions: contracts.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: name + ",soul,mcp,backend,cmd,host,tags"},
		{verb: "list", role: contracts.RoleViewer, sessions: contracts.SessionAll, effect: contracts.EffectRead, params: ""},
		{verb: "show", role: contracts.RoleViewer, sessions: contracts.SessionAll, effect: contracts.EffectRead, params: name},
		{verb: "set-soul", role: contracts.RoleOperator, sessions: contracts.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: name + ",soul*"},
		{verb: "set-reply", role: contracts.RoleOperator, sessions: contracts.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: "name,rule"},
		{verb: "rename", role: contracts.RoleOperator, sessions: contracts.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: name + ",new-name*"},
		{verb: "delete", role: contracts.RoleOperator, sessions: contracts.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: name},
		{verb: "set-description", role: contracts.RoleOperator, sessions: contracts.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: name + "," + value},
		{verb: "set-color", role: contracts.RoleOperator, sessions: contracts.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: name + "," + value},
		{verb: "set-avatar", role: contracts.RoleOperator, sessions: contracts.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: name + "," + value},
		{verb: "set-language", role: contracts.RoleOperator, sessions: contracts.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: name + "," + value},
		{verb: "set-tags", role: contracts.RoleOperator, sessions: contracts.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: name + "," + value},
		{verb: "set-model", role: contracts.RoleOperator, sessions: contracts.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: name + "," + value},
		{verb: "set-host", role: contracts.RoleOperator, sessions: contracts.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: name + "," + value},
		{verb: "set-account", role: contracts.RoleOperator, sessions: contracts.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: name + "," + value},
		{verb: "set-fallback", role: contracts.RoleOperator, sessions: contracts.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: name + "," + value},
		{verb: "set-budget", role: contracts.RoleOperator, sessions: contracts.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: name + ",session-cost"},
		{verb: "set-memory-budget", role: contracts.RoleOperator, sessions: contracts.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: name + ",memory-recall,skills-menu,skills-expansion"},
		{verb: "set-default", role: contracts.RoleOperator, sessions: contracts.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: "name"},
	}
	for _, leaf := range want {
		checkAgentLeafFacts(t, reg, leaf)
	}
}

func checkAgentLeafFacts(t *testing.T, reg *cli.Registry, leaf agentLeafFacts) {
	t.Helper()
	path := []string{nsAgent, leaf.verb}
	facts, ok := reg.Index().Mounted(path)
	if !ok {
		t.Fatalf("agent %s is not mounted in the tree", leaf.verb)
	}
	if facts.Role != leaf.role || facts.Sessions != leaf.sessions || facts.Stewards != contracts.SessionAll {
		t.Errorf("agent %s: role %v, sessions %v, stewards %v; want %v, %v, all", leaf.verb, facts.Role, facts.Sessions, facts.Stewards, leaf.role, leaf.sessions)
	}
	if facts.Effect != leaf.effect || fmt.Sprint(facts.Resource) != leaf.resource {
		t.Errorf("agent %s: effect %v, resource %q; want %v, %q", leaf.verb, facts.Effect, facts.Resource, leaf.effect, leaf.resource)
	}
	if !facts.Announced || facts.Plugins || facts.StateLocked || facts.Daemon != contracts.DaemonNone || facts.Self {
		t.Errorf("agent %s: announced %v, plugins %v, state locked %v, daemon %v, self %v; want announced, none of the others", leaf.verb, facts.Announced, facts.Plugins, facts.StateLocked, facts.Daemon, facts.Self)
	}
	if bound := reg.DeclaredBound(path); bound != contracts.DefaultBound {
		t.Errorf("agent %s: bound %v, want the default %v", leaf.verb, bound, contracts.DefaultBound)
	}
	if got := agentParamSpec(facts.Params); got != leaf.params {
		t.Errorf("agent %s: params %q, want %q", leaf.verb, got, leaf.params)
	}
}

func agentParamSpec(params []contracts.Param) string {
	parts := make([]string, 0, len(params))
	for _, param := range params {
		name := param.Name
		if param.Required {
			name += "*"
		}
		parts = append(parts, name)
	}
	return strings.Join(parts, ",")
}

func TestAgentSecretAndCommandParamsAreMasked(t *testing.T) {
	reg := realRegistry(t)
	facts, ok := reg.Index().Mounted([]string{nsAgent, "create"})
	if !ok {
		t.Fatal("agent create is not mounted in the tree")
	}
	shown := make(map[string]contracts.Shown)
	for _, param := range facts.Params {
		shown[param.Name] = param.Shown
	}
	if shown["mcp"] != contracts.ShownSecret {
		t.Errorf("agent create --mcp shown as %v, want secret", shown["mcp"])
	}
	if shown["cmd"] != contracts.ShownCommand {
		t.Errorf("agent create --cmd shown as %v, want command line", shown["cmd"])
	}
}
