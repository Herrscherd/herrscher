//go:build unix

package host

import (
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/daemontest"
)

func resumeHubWith(t *testing.T, sess state.Session) (*hub, *state.State) {
	t.Helper()
	layout := isolatedRuntimeDir(t)
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(sess, nil); err != nil {
		t.Fatalf("AddSession: %v", err)
	}
	if err := layout.Check(daemonlink.SessionCommandPath(layout, "", sess.Name)); err != nil {
		t.Fatal(err)
	}
	daemontest.Handle(t, daemonlink.SessionCommandPath(layout, "", sess.Name), hangUp)
	h := newHub(st, &stubBridges{}, nil, t.TempDir(), nil, nil, testApprovals(t), newSessionTable(clitext.NewMessages(), nil, nil), config.PluginWritesAllow)
	h.runtime = layout
	return h, st
}

func TestResumeKeepsAnArchivedSessionArchivedWhenItCannotGoLive(t *testing.T) {
	name := "resume-" + turn.NewID()
	h, st := resumeHubWith(t, state.Session{Person: authz.LocalPersonID, Name: name, Archived: true, Incarnation: "incarnation"})
	if err := h.Resume(name); err == nil {
		t.Fatal("Resume with a taken command socket succeeded")
	}
	if sess, _ := st.FindSession(name); !sess.Archived {
		t.Fatal("a session that never went live was persisted as unarchived")
	}
}

func TestRestartWithResumeKeepsTheOldTokenWhenItCannotGoLive(t *testing.T) {
	name := "restart-" + turn.NewID()
	h, st := resumeHubWith(t, state.Session{Person: authz.LocalPersonID, Name: name, ResumeToken: "old", Incarnation: "incarnation"})
	if err := h.RestartWithResume(name, "new"); err == nil {
		t.Fatal("RestartWithResume with a taken command socket succeeded")
	}
	if sess, _ := st.FindSession(name); sess.ResumeToken != "old" {
		t.Fatalf("resume token = %q after a failed restart, want the old one", sess.ResumeToken)
	}
}
