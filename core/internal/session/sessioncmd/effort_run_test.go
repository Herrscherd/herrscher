package sessioncmd

import (
	"context"
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
)

func effortRun(h *stage, effort string) error {
	_, err := h.needs().effort(context.Background(), args("name", "s1", "effort", effort))
	return err
}

func TestSessionEffortSetsTheLevelAndKeepsTheConversation(t *testing.T) {
	h, sup, st := switchGuardHandler(t, nil)
	if err := st.SetResumeToken("s1", "tok-1"); err != nil {
		t.Fatal(err)
	}

	if err := effortRun(h, "high"); err != nil {
		t.Fatal(err)
	}
	sess, _ := st.FindSession("s1")
	if sess.Cmd != "banyan --effort high" {
		t.Fatalf("Cmd = %q, want the effort set", sess.Cmd)
	}
	if sess.ResumeToken != "tok-1" {
		t.Fatalf("ResumeToken = %q, the conversation must survive an effort change", sess.ResumeToken)
	}
	if len(sup.restarted) != 1 || sup.restarted[0].Command != "banyan --effort high" {
		t.Fatalf("the session must restart with the new effort: %+v", sup.restarted)
	}
}

func TestSessionEffortReplacesAPreviousLevel(t *testing.T) {
	h, _, st := switchGuardHandler(t, nil)
	if _, err := st.SetSessionCmd("s1", "banyan --effort low"); err != nil {
		t.Fatal(err)
	}

	if err := effortRun(h, "max"); err != nil {
		t.Fatal(err)
	}
	if sess, _ := st.FindSession("s1"); sess.Cmd != "banyan --effort max" {
		t.Fatalf("Cmd = %q, want one effort level only", sess.Cmd)
	}
}

func TestSessionEffortRefusesALevelTheModelDoesNotOffer(t *testing.T) {
	h, sup, st := switchGuardHandler(t, nil)
	errEffortNotOffered := errors.New("effort not offered")
	launchWorld(h).EffortErr = errEffortNotOffered

	err := effortRun(h, "max")
	if !errors.Is(err, errEffortNotOffered) {
		t.Fatalf("err = %v, want the effort refusal", err)
	}
	if len(sup.restarted) != 0 {
		t.Fatalf("a refused effort must not restart the session: %d restarts", len(sup.restarted))
	}
	if sess, _ := st.FindSession("s1"); sess.Cmd != "banyan" {
		t.Fatalf("a refused effort changed the command: %q", sess.Cmd)
	}
}

func TestSessionEffortRefusesWhileTheSessionIsInATurn(t *testing.T) {
	h, sup, st := switchGuardHandler(t, func(string) bool { return true })

	err := effortRun(h, "high")
	if !errors.Is(err, lifecycle.ErrInTurn) {
		t.Fatalf("err = %v, want lifecycle.ErrInTurn", err)
	}
	if len(sup.restarted) != 0 {
		t.Fatalf("a busy session must not restart: %d restarts", len(sup.restarted))
	}
	if sess, _ := st.FindSession("s1"); sess.Cmd != "banyan" {
		t.Fatalf("a busy session changed its command: %q", sess.Cmd)
	}
}

func TestSessionEffortOnAnUnknownSessionIsNotFound(t *testing.T) {
	h, _, _ := switchGuardHandler(t, nil)

	_, err := h.needs().effort(context.Background(), args("name", "nope", "effort", "high"))
	var notFound *roster.NotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("err = %v, want a session not found", err)
	}
}
