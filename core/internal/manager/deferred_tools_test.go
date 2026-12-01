package manager

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func TestAgentDeferredToolsFollowsTheAgentHome(t *testing.T) {
	store := agent.NewStore(t.TempDir())
	if _, err := store.Create(agent.CreateSpec{Name: "lazy", DeferredTools: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(agent.CreateSpec{Name: "plain"}); err != nil {
		t.Fatal(err)
	}
	h := &Handler{agents: store}
	if !h.agentDeferredTools("lazy") {
		t.Fatal("agent with the switch: sessions do not inherit deferred tools")
	}
	if h.agentDeferredTools("plain") {
		t.Fatal("agent without the switch: sessions inherit deferred tools")
	}
	if h.agentDeferredTools("") {
		t.Fatal("a session with no agent inherits deferred tools")
	}
}

func TestNewSessionRecordCarriesTheDeferredSwitch(t *testing.T) {
	record := newSessionRecord(createRequest{name: "s", deferred: true}, workspace{}, "", "")
	if !record.DeferredTools {
		t.Fatal("session record lost the deferred tools switch")
	}
	if plain := newSessionRecord(createRequest{name: "s"}, workspace{}, "", ""); plain.DeferredTools {
		t.Fatal("session record turned deferred tools on without the switch")
	}
}

func TestSessionDeferredToolsOverridesTheAgentDefault(t *testing.T) {
	store := agent.NewStore(t.TempDir())
	if _, err := store.Create(agent.CreateSpec{Name: "lazy", DeferredTools: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(agent.CreateSpec{Name: "plain"}); err != nil {
		t.Fatal(err)
	}
	h := &Handler{agents: store}
	cases := []struct {
		name  string
		agent string
		args  map[string]string
		want  bool
	}{
		{"agent on, not given inherits on", "lazy", nil, true},
		{"agent on, false turns it off", "lazy", map[string]string{"deferred_tools": "false"}, false},
		{"agent on, true stays on", "lazy", map[string]string{"deferred_tools": "true"}, true},
		{"agent off, not given inherits off", "plain", nil, false},
		{"agent off, true turns it on", "plain", map[string]string{"deferred_tools": "true"}, true},
		{"agent off, false stays off", "plain", map[string]string{"deferred_tools": "false"}, false},
		{"no agent, not given is off", "", nil, false},
		{"no agent, true turns it on", "", map[string]string{"deferred_tools": "true"}, true},
		{"no agent, false stays off", "", map[string]string{"deferred_tools": "false"}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := h.sessionDeferredTools(contracts.Input{Args: tc.args}, tc.agent)
			if err != nil {
				t.Fatalf("sessionDeferredTools: %v", err)
			}
			if got != tc.want {
				t.Fatalf("sessionDeferredTools = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestSessionDeferredToolsRefusesAnyOtherValue(t *testing.T) {
	h := &Handler{agents: agent.NewStore(t.TempDir())}
	for _, raw := range []string{"yes", "on", "1", "TRUE"} {
		_, err := h.sessionDeferredTools(contracts.Input{Args: map[string]string{"deferred_tools": raw}}, "")
		var invalid *InvalidValueError
		if !errors.As(err, &invalid) {
			t.Fatalf("deferred_tools=%q: err = %v, want InvalidValueError", raw, err)
		}
	}
}

func TestAgentSetDeferredToolsRunTogglesTheAgent(t *testing.T) {
	h, _, _, _, _, _ := newTestHandler(t, "")
	if _, err := h.agents.Create(agent.CreateSpec{Name: "reviewer"}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := h.agentSetDeferredToolsRun(ctx, contracts.Input{Args: map[string]string{"name": "reviewer", "enabled": "true"}}); err != nil {
		t.Fatalf("turn on: %v", err)
	}
	if !h.agentDeferredTools("reviewer") {
		t.Fatal("agent still off after set-deferred-tools true")
	}
	if _, err := h.agentSetDeferredToolsRun(ctx, contracts.Input{Args: map[string]string{"name": "reviewer", "enabled": "false"}}); err != nil {
		t.Fatalf("turn off: %v", err)
	}
	if h.agentDeferredTools("reviewer") {
		t.Fatal("agent still on after set-deferred-tools false")
	}
	if _, err := h.agentSetDeferredToolsRun(ctx, contracts.Input{Args: map[string]string{"name": "reviewer", "enabled": "maybe"}}); err == nil {
		t.Fatal("set-deferred-tools accepted maybe")
	}
}
