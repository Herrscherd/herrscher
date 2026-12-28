package host

import (
	"context"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type answeringDaemon struct {
	reply   string
	failure error
	path    string
	argv    []string
}

func (d *answeringDaemon) forwarder() seedCommandForwarder {
	return func(_ context.Context, path string, argv []string) (string, bool, error) {
		d.path = path
		d.argv = slices.Clone(argv)
		return d.reply, true, d.failure
	}
}

func TestAForwardedSeedLeavesTheTaskDoneMarkToTheDaemon(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "w1"}, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.SetTaskDone("w1", true); err != nil {
		t.Fatal(err)
	}
	daemon := &answeringDaemon{reply: "réponse du démon"}

	desk := oneShotDesk{store: st, instID: "inst", forward: daemon.forwarder()}
	reply, err := desk.Ask(t.Context(), sessioncmd.OneShot{Session: "w1", Task: "tâche", TurnID: "turn-1"})
	if err != nil {
		t.Fatal(err)
	}
	if reply != "réponse du démon" {
		t.Fatalf("reply = %q, want the daemon reply", reply)
	}
	if len(daemon.argv) < 3 || daemon.argv[0] != nsSession || daemon.argv[1] != verbSeed {
		t.Fatalf("forwarded argv = %v, want the session seed command", daemon.argv)
	}
	sess, ok := st.FindSession("w1")
	if !ok {
		t.Fatal("session w1 vanished")
	}
	if !sess.TaskDone {
		t.Fatal("a forwarded seed touched the task done mark in this process, want the daemon to own that mark")
	}
}
