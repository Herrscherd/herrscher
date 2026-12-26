package host

import (
	"io"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestASeedTurnOpeningClearsTheTaskDoneMark(t *testing.T) {
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	sess := state.Session{Person: authz.LocalPersonID, Name: "seed"}
	if err := st.AddSessionInSlot(sess, nil); err != nil {
		t.Fatal(err)
	}
	if err := st.SetTaskDone("seed", true); err != nil {
		t.Fatal(err)
	}
	runtime := oneShotSeedRuntime{asked: seedDesk(t), persists: newPersistWrites(), messages: clitext.NewMessages(), warnings: io.Discard, clearTaskDone: clearTaskDoneIn(st)}
	_, gate := seedDriver(sess, runtime)

	runtime.sinkThrough(gate, sess).Marks.Opened(t.Context(), "turn-1", "relis")

	got, ok := st.FindSession("seed")
	if !ok {
		t.Fatal("session seed vanished")
	}
	if got.TaskDone {
		t.Fatal("the seed turn opened and the task done mark stayed, want it cleared")
	}
}
