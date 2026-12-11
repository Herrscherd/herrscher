package manager

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

var errEffortNotOffered = errors.New("effort not offered")

func TestSessionCreateAppendsTheCheckedEffortToItsCommand(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	ownedModels(h, map[string]string{"gw-banyan-opal-5": "banyan"})
	var gotCmd, gotModel, gotEffort string
	h.SetEffortValidator(func(cmd, modelID, effort string) error {
		gotCmd, gotModel, gotEffort = cmd, modelID, effort
		return nil
	})
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}

	if _, err := h.sessionCreateRun(context.Background(), args("name", "demo", "model", "gw-banyan-opal-5", "effort", "high")); err != nil {
		t.Fatal(err)
	}
	sess, ok := st.FindSession("demo")
	if !ok {
		t.Fatal("session not persisted")
	}
	if !strings.HasSuffix(sess.Cmd, " --effort high") {
		t.Fatalf("Cmd = %q, want the effort appended", sess.Cmd)
	}
	if gotModel != "gw-banyan-opal-5" || gotEffort != "high" || gotCmd == "" {
		t.Fatalf("validator got cmd %q model %q effort %q", gotCmd, gotModel, gotEffort)
	}
}

func TestSessionCreateRefusesAnEffortTheModelDoesNotOffer(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	ownedModels(h, map[string]string{"gw-banyan-opal-5": "banyan"})
	h.SetEffortValidator(func(_, _, _ string) error { return errEffortNotOffered })
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}

	_, err := h.sessionCreateRun(context.Background(), args("name", "demo", "model", "gw-banyan-opal-5", "effort", "max"))
	if !errors.Is(err, errEffortNotOffered) {
		t.Fatalf("error = %v, want the effort refusal", err)
	}
	if _, ok := st.FindSession("demo"); ok {
		t.Fatal("a refused effort must not create the session")
	}
}

func TestSessionCreateWithoutAnEffortSkipsTheEffortCheck(t *testing.T) {
	h, _, _, _, _, st := newTestHandler(t, "")
	ownedModels(h, map[string]string{"gw-banyan-opal-5": "banyan"})
	h.SetEffortValidator(func(_, _, _ string) error { return errEffortNotOffered })
	if err := st.SetHome(state.HomeRef{ID: "cat1", Type: "category"}); err != nil {
		t.Fatal(err)
	}

	if _, err := h.sessionCreateRun(context.Background(), args("name", "demo", "model", "gw-banyan-opal-5")); err != nil {
		t.Fatalf("a create without --effort must not call the effort check: %v", err)
	}
	if sess, _ := st.FindSession("demo"); strings.Contains(sess.Cmd, "--effort") {
		t.Fatalf("Cmd = %q, no effort was asked", sess.Cmd)
	}
}
