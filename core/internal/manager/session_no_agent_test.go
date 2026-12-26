package manager

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func TestSessionCreateWithoutAgentIgnoresTheDaemonDefault(t *testing.T) {
	h, _, st := newFallbackHandler(t, readOf("work", 10), readOf("perso", 10))
	if _, err := storeOf(t, h).Create(agent.CreateSpec{Name: "rin", Backend: "banyan"}); err != nil {
		t.Fatal(err)
	}
	if err := storeOf(t, h).SetAccount("rin", "perso"); err != nil {
		t.Fatal(err)
	}
	if err := storeOf(t, h).SetDefault("rin"); err != nil {
		t.Fatal(err)
	}
	if _, err := h.sessionCreateRun(localCtx(), args("name", "bare", "vendor", "banyan", "no-agent", "true")); err != nil {
		t.Fatal(err)
	}
	sess, ok := st.FindSession("bare")
	if !ok || sess.Account != "" {
		t.Fatalf("session account = %q (found %v), want no agent and so no default account", sess.Account, ok)
	}
}

func TestSessionCreateRefusesNoAgentWithAnAgent(t *testing.T) {
	h, _, _ := newFallbackHandler(t, readOf("work", 10), readOf("perso", 10))
	if _, err := storeOf(t, h).Create(agent.CreateSpec{Name: "rin", Backend: "banyan"}); err != nil {
		t.Fatal(err)
	}

	_, err := h.sessionCreateRun(localCtx(), args("name", "both", "vendor", "banyan", "agent", "rin", "no-agent", "true"))
	if !errors.Is(err, ErrConflictingAgent) {
		t.Fatalf("err = %v, want ErrConflictingAgent", err)
	}
}
