package manager

import (
	"testing"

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
