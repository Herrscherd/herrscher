package sessioncmd

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/session/launch"
)

func TestSessionCreateWithoutAgentIgnoresTheDaemonDefault(t *testing.T) {
	h, _, st := forumHandler(t)
	createBanyanRin(t, h)
	if err := storeOf(t, h).SetAccount("rin", "perso"); err != nil {
		t.Fatal(err)
	}
	if err := storeOf(t, h).SetDefault("rin"); err != nil {
		t.Fatal(err)
	}

	sess := createdSession(t, h, st, args("name", "bare", "vendor", "banyan", "no-agent", "true"))
	if sess.Agent != "" || sess.Account != "" {
		t.Fatalf("session runs agent %q on account %q, want no agent and so no default account", sess.Agent, sess.Account)
	}
}

func TestSessionCreateRefusesNoAgentWithAnAgent(t *testing.T) {
	h, _, st := forumHandler(t)
	createBanyanRin(t, h)

	_, err := h.needs().create(localCtx(), args("name", "both", "vendor", "banyan", "agent", "rin", "no-agent", "true"))
	if !errors.Is(err, launch.ErrConflictingAgent) {
		t.Fatalf("err = %v, want ErrConflictingAgent", err)
	}
	if _, found := st.FindSession("both"); found {
		t.Fatal("a refused creation recorded its session")
	}
}
