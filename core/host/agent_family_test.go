package host

import (
	"context"
	"fmt"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type agentLeafFacts struct {
	verb     string
	role     contracts.Role
	sessions command.SessionAccess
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
		{verb: "create", role: contracts.RoleOperator, sessions: command.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: name + ",soul,mcp,backend,cmd,host,tags"},
		{verb: "list", role: contracts.RoleViewer, sessions: command.SessionAll, effect: contracts.EffectRead, params: ""},
		{verb: "show", role: contracts.RoleViewer, sessions: command.SessionAll, effect: contracts.EffectRead, params: name},
		{verb: "set-soul", role: contracts.RoleOperator, sessions: command.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: name + ",soul*"},
		{verb: "set-reply", role: contracts.RoleOperator, sessions: command.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: "name,rule"},
		{verb: "rename", role: contracts.RoleOperator, sessions: command.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: name + ",new-name*"},
		{verb: "delete", role: contracts.RoleOperator, sessions: command.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: name},
		{verb: "set-description", role: contracts.RoleOperator, sessions: command.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: name + "," + value},
		{verb: "set-color", role: contracts.RoleOperator, sessions: command.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: name + "," + value},
		{verb: "set-avatar", role: contracts.RoleOperator, sessions: command.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: name + "," + value},
		{verb: "set-language", role: contracts.RoleOperator, sessions: command.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: name + "," + value},
		{verb: "set-tags", role: contracts.RoleOperator, sessions: command.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: name + "," + value},
		{verb: "set-model", role: contracts.RoleOperator, sessions: command.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: name + "," + value},
		{verb: "set-host", role: contracts.RoleOperator, sessions: command.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: name + "," + value},
		{verb: "set-account", role: contracts.RoleOperator, sessions: command.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: name + "," + value},
		{verb: "set-fallback", role: contracts.RoleOperator, sessions: command.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: name + "," + value},
		{verb: "set-visibility", role: contracts.RoleOperator, sessions: command.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: name + "," + value},
		{verb: "set-budget", role: contracts.RoleOperator, sessions: command.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: name + ",session-cost"},
		{verb: "set-memory-budget", role: contracts.RoleOperator, sessions: command.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: name + ",memory-recall,skills-menu,skills-expansion"},
		{verb: "set-default", role: contracts.RoleOperator, sessions: command.SessionAsks, effect: contracts.EffectWrite, resource: "agent", params: "name"},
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
	if facts.Role != leaf.role || facts.Sessions != leaf.sessions || facts.Stewards != command.SessionAll {
		t.Errorf("agent %s: role %v, sessions %v, stewards %v; want %v, %v, all", leaf.verb, facts.Role, facts.Sessions, facts.Stewards, leaf.role, leaf.sessions)
	}
	if facts.Effect != leaf.effect || fmt.Sprint(facts.Resource) != leaf.resource {
		t.Errorf("agent %s: effect %v, resource %q; want %v, %q", leaf.verb, facts.Effect, facts.Resource, leaf.effect, leaf.resource)
	}
	if !facts.Announced || facts.Plugins || facts.StateLocked || facts.Daemon != command.DaemonNone || facts.Self {
		t.Errorf("agent %s: announced %v, plugins %v, state locked %v, daemon %v, self %v; want announced, none of the others", leaf.verb, facts.Announced, facts.Plugins, facts.StateLocked, facts.Daemon, facts.Self)
	}
	if bound := reg.DeclaredBound(path); bound != command.DefaultBound {
		t.Errorf("agent %s: bound %v, want the default %v", leaf.verb, bound, command.DefaultBound)
	}
	if got := agentParamSpec(facts.Params); got != leaf.params {
		t.Errorf("agent %s: params %q, want %q", leaf.verb, got, leaf.params)
	}
}

func agentParamSpec(params []command.Param) string {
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

func TestMaskedParamsOfMountedFamiliesAreHiddenInTheRendering(t *testing.T) {
	h := redactionHub(t)
	tests := []struct {
		name string
		args []string
		want string
	}{
		{name: "agent create masks its MCP command line", args: []string{"agent", "create", "--name", "a1", "--mcp", "npx srv --token hunter2"}, want: "agent create --mcp … --name a1"},
		{name: "agent create masks the secret inside its backend command", args: []string{"agent", "create", "--name", "a1", "--cmd", "banyan --api-key hunter2"}, want: `agent create --cmd "banyan --api-key …" --name a1`},
		{name: "env set masks its value", args: []string{"env", "set", "--key", "API_HOST", "--value", "hunter2"}, want: "env set --key API_HOST --value …"},
		{name: "mcp add masks the password of its URL", args: []string{"mcp", "add", "--name", "m1", "--url", "https://u:hunter2@host.example/mcp"}, want: "mcp add --name m1 --url https://host.example/mcp"},
		{name: "mcp add masks its env", args: []string{"mcp", "add", "--name", "m1", "--env", "TOKEN=hunter2"}, want: "mcp add --env … --name m1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := shownFor(t, h, tt.args...)
			if strings.Contains(got, "hunter2") {
				t.Fatalf("the displayed subject carries the value: %q", got)
			}
			if got != tt.want {
				t.Fatalf("displayed subject = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestASessionAndAStewardReadAgentsAndPutACreateToTheOperator(t *testing.T) {
	reg := productionRegistry(t)
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "autre"}, {Name: "lead"}}, map[string]string{authz.SessionPrefix + "lead": "steward"})
	h := authzHubOver(t, st, reg)
	sessions := []struct {
		name   string
		holder authz.Holder
	}{{"revue", authz.Agent()}, {"autre", authz.Agent()}, {"lead", authz.Steward()}}
	for _, session := range sessions {
		ctx := authz.WithPrincipal(context.Background(), authz.SessionPrincipal(session.name))
		if _, err := h.door.authorize(ctx, []string{nsAgent, "list"}); err != nil {
			t.Fatalf("session %q was refused agent list through the hub: %v", session.name, err)
		}
	}
	create := []string{nsAgent, "create", "--name", "a1"}
	for _, session := range sessions {
		ctx := authz.WithPrincipal(context.Background(), authz.SessionPrincipal(session.name))
		kind, typed := hubRefusal(ctx, h, create)
		if session.holder == authz.Steward() {
			if _, err := h.door.authorize(ctx, create); err != nil {
				t.Fatalf("steward %q was refused agent create through the hub: %v", session.name, err)
			}
			continue
		}
		if !typed || kind != authz.RefusalSessionAlone {
			t.Fatalf("session %q running agent create: refusal = %v, want session-alone", session.name, kind)
		}
		request := authz.RequestOf(reg.Index().Verb([]string{nsAgent, "create"}))
		request.Principal = authz.SessionPrincipal(session.name)
		if !authz.Escalable(request, session.holder) {
			t.Fatalf("session %q's agent create is not put to the operator", session.name)
		}
	}
}
