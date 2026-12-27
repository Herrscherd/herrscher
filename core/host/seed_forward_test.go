package host

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestAForwardedSeedLeavesTheTaskDoneMarkToTheDaemon(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "w1"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.SetTaskDone("w1", true); err != nil {
		t.Fatal(err)
	}
	var forwarded []string
	forward := func(_ context.Context, _ string, argv []string) (string, bool, error) {
		forwarded = argv
		return "réponse du démon", true, nil
	}

	desk := oneShotDesk{store: st, instID: "inst", forward: func() seedCommandForwarder { return forward }}
	reply, err := desk.Ask(t.Context(), sessioncmd.OneShot{Session: "w1", Task: "tâche", TurnID: "turn-1"})
	if err != nil {
		t.Fatal(err)
	}
	if reply != "réponse du démon" {
		t.Fatalf("reply = %q, want the daemon reply", reply)
	}
	if len(forwarded) < 3 || forwarded[0] != nsSession || forwarded[1] != verbSeed {
		t.Fatalf("forwarded argv = %v, want the session seed command", forwarded)
	}
	sess, ok := st.FindSession("w1")
	if !ok {
		t.Fatal("session w1 vanished")
	}
	if !sess.TaskDone {
		t.Fatal("a forwarded seed touched the task done mark in this process, want the daemon to own that mark")
	}
}
