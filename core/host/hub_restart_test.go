package host

import (
	"io"
	"path/filepath"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/statesavestest"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func TestRestartWithResumeKeepsOldTokenAndMarkOnDiskWhenPersistFails(t *testing.T) {
	name := "restore-" + turn.NewID()
	path := filepath.Join(t.TempDir(), "state.json")
	st := state.NewState(path)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: name, ResumeToken: "old", InterruptedTurn: "turn-1", Incarnation: "incarnation"}, nil); err != nil {
		t.Fatal(err)
	}
	statesavestest.Block(t, path)
	partDir := t.TempDir()
	h := newHub(st, nil, nil, partDir, nil, nil, testApprovals(t), newSessionTable(clitext.NewMessages(), nil, nil), config.PluginWritesAllow, withWarnings(io.Discard))
	h.runtime = isolatedRuntimeDir(t)
	h.startBridge = func(state.Session, time.Duration) error { return nil }

	if err := h.RestartWithResume(name, "new"); err == nil {
		t.Fatal("RestartWithResume succeeded although the state could not be saved")
	}
	onDisk, err := state.ReadState(path)
	if err != nil {
		t.Fatal(err)
	}
	disk, _ := onDisk.FindSession(name)
	if disk.ResumeToken != "old" || disk.InterruptedTurn != "turn-1" {
		t.Fatalf("state file after a failed restore = token %q, mark %q, want old and turn-1", disk.ResumeToken, disk.InterruptedTurn)
	}
	memory, _ := st.FindSession(name)
	if memory.ResumeToken != "old" || memory.InterruptedTurn != "turn-1" {
		t.Fatalf("memory after a failed restore = token %q, mark %q, want old and turn-1", memory.ResumeToken, memory.InterruptedTurn)
	}
	if entries := transcripts.Read(discardLogger(), transcripts.Path(partDir, name), 10); len(entries) != 0 {
		t.Fatalf("transcript = %+v after a failed restore, want no notice", entries)
	}
}
