package sessioncmd

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/session/parkedturns"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/foldertest"
)

const (
	relaunchSoul  = "PERSONA"
	relaunchAgent = "banyan"
)

func relaunchHandler(t *testing.T) (*stage, *fakeSup, *state.State) {
	t.Helper()
	return relaunchHandlerIn(t, t.TempDir())
}

func relaunchHandlerIn(t *testing.T, folder string) (*stage, *fakeSup, *state.State) {
	t.Helper()
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1", ChannelID: "42", Type: "text", Vendor: relaunchAgent, Cmd: relaunchAgent, Agent: relaunchAgent, Worktree: folder}, nil); err != nil {
		t.Fatal(err)
	}
	sup := &fakeSup{}
	h := stageOver(t, homesOf(home.Needs{Home: &fakeChannelAdmin{}}), sup, &fakeWT{path: t.TempDir(), scratchBase: t.TempDir()}, st)
	h.agents = foldertest.Agents(t, agent.CreateSpec{Name: relaunchAgent, Soul: relaunchSoul, Backend: relaunchAgent}, "")
	launchWorld(h)
	return h, sup, st
}

func relaunchRun(h *stage) (lifecycle.Relaunched, error) {
	return h.needs().Desk.Relaunch(context.Background(), "s1")
}

func TestSessionRelaunchKeepsTheConversationAndDeliversTheCurrentSoul(t *testing.T) {
	h, sup, st := relaunchHandler(t)
	if err := st.SetResumeToken("s1", "tok-1"); err != nil {
		t.Fatal(err)
	}

	relaunched, err := relaunchRun(h)
	if err != nil {
		t.Fatal(err)
	}
	if !relaunched.ResumesConversation {
		t.Fatal("a session with a resume token must keep its conversation")
	}
	if len(sup.restarted) != 1 {
		t.Fatalf("restarts = %d, want the engine restarted once", len(sup.restarted))
	}
	sess, _ := st.FindSession("s1")
	if sess.SoulFingerprint != agent.SoulFingerprint(relaunchSoul) {
		t.Fatalf("SoulFingerprint = %q, want the fingerprint of the current soul", sess.SoulFingerprint)
	}
	if persona := foldertest.Read(t, sess.Worktree).Persona; persona != relaunchSoul {
		t.Fatalf("persona in the folder = %q, want the current soul", persona)
	}
	if sess.ResumeToken != "tok-1" {
		t.Fatalf("ResumeToken = %q, the conversation must survive a relaunch", sess.ResumeToken)
	}
}

func TestSessionRelaunchSaysSoWhenTheConversationCannotResume(t *testing.T) {
	h, _, _ := relaunchHandler(t)

	relaunched, err := relaunchRun(h)
	if err != nil {
		t.Fatal(err)
	}
	if relaunched.ResumesConversation {
		t.Fatal("a session without a resume token cannot keep a conversation")
	}
}

func TestSessionRelaunchRefusesWhileTheSessionIsInATurn(t *testing.T) {
	h, sup, st := relaunchHandler(t)
	h.claims.turn = func(string) (func(), bool) { return nil, false }

	if _, err := relaunchRun(h); !errors.Is(err, lifecycle.ErrInTurn) {
		t.Fatalf("err = %v, want lifecycle.ErrInTurn", err)
	}
	if len(sup.restarted) != 0 {
		t.Fatalf("a busy session must not restart: %d restarts", len(sup.restarted))
	}
	if sess, _ := st.FindSession("s1"); sess.SoulFingerprint != "" {
		t.Fatalf("a refused relaunch recorded a soul: %q", sess.SoulFingerprint)
	}
}

func TestSessionRelaunchLeavesTheSessionAsItWasWhenTheLaunchFails(t *testing.T) {
	h, sup, st := relaunchHandler(t)
	if err := st.SetResumeToken("s1", "tok-1"); err != nil {
		t.Fatal(err)
	}
	sup.stopErrs = []error{errors.New("engine did not stop")}

	if _, err := relaunchRun(h); err == nil {
		t.Fatal("a failed launch must report an error")
	}
	sess, _ := st.FindSession("s1")
	if sess.SoulFingerprint != "" {
		t.Fatalf("a failed launch recorded the soul: %q", sess.SoulFingerprint)
	}
	if sess.ResumeToken != "tok-1" || sess.Cmd != relaunchAgent {
		t.Fatalf("a failed launch changed the session: token %q, cmd %q", sess.ResumeToken, sess.Cmd)
	}
}

func TestSessionRelaunchTwoAtOnceOpenOneEngine(t *testing.T) {
	h, sup, _ := relaunchHandler(t)
	var turn sync.Mutex
	h.claims.turn = func(string) (func(), bool) {
		if !turn.TryLock() {
			return nil, false
		}
		return turn.Unlock, true
	}
	var second error
	sup.onRestart = func() {
		_, second = relaunchRun(h)
	}

	if _, err := relaunchRun(h); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(second, lifecycle.ErrInTurn) {
		t.Fatalf("second relaunch err = %v, want lifecycle.ErrInTurn", second)
	}
	if len(sup.restarted) != 1 {
		t.Fatalf("restarts = %d, want one engine only", len(sup.restarted))
	}
}

func TestSessionRelaunchRefusesASessionThatCanReceiveNoSoul(t *testing.T) {
	h, sup, _ := relaunchHandlerIn(t, "")
	if _, err := relaunchRun(h); !errors.Is(err, lifecycle.ErrRelaunchNoFolder) {
		t.Fatalf("err = %v, want lifecycle.ErrRelaunchNoFolder", err)
	}
	if len(sup.restarted) != 0 {
		t.Fatalf("a refused relaunch restarted the session %d times", len(sup.restarted))
	}
}

func TestSessionRelaunchRefusesASessionThatIsNotReadyForOne(t *testing.T) {
	cases := []struct {
		name  string
		state func(st *state.State) error
		want  error
	}{
		{"archived", func(st *state.State) error { return st.SetArchived("s1", true) }, lifecycle.ErrRelaunchArchived},
		{"with a turn in its queue", func(st *state.State) error {
			_, err := st.AddParkedTurn("s1", parkedturns.Turn{ID: "1", Event: contracts.Event{T: eventwire.EventInput, Text: "next"}}, 8)
			return err
		}, lifecycle.ErrRelaunchQueued},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, sup, st := relaunchHandler(t)
			if err := tc.state(st); err != nil {
				t.Fatal(err)
			}
			if _, err := relaunchRun(h); !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if len(sup.restarted) != 0 {
				t.Fatalf("a refused relaunch restarted the session %d times", len(sup.restarted))
			}
		})
	}
}

func TestSessionRelaunchFailsWhenTheSoulCannotBeWritten(t *testing.T) {
	folder := t.TempDir()
	if err := os.WriteFile(filepath.Join(folder, ".herrscher"), []byte("in the way"), 0o600); err != nil {
		t.Fatal(err)
	}
	h, sup, st := relaunchHandlerIn(t, folder)
	if _, err := relaunchRun(h); err == nil {
		t.Fatal("a relaunch that delivered no soul succeeded")
	}
	if sess, _ := st.FindSession("s1"); sess.SoulFingerprint != "" || len(sup.restarted) != 0 {
		t.Fatalf("soul %q recorded, %d restarts, want neither", sess.SoulFingerprint, len(sup.restarted))
	}
}

func TestSessionSwitchRecordsTheSoulItDelivers(t *testing.T) {
	h, st := twoAgentHandler(t)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "s1", Agent: "of-banyan", Vendor: "cypress", Cmd: "agent", Worktree: t.TempDir(), SoulFingerprint: agent.SoulFingerprint("OLD")}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := h.needs().switchBackend(context.Background(), args("name", "s1", "vendor", "banyan", "cmd", "banyan", "handoff", "none")); err != nil {
		t.Fatal(err)
	}
	if sess, _ := st.FindSession("s1"); sess.SoulFingerprint != agent.SoulFingerprint("SOUL OF banyan") {
		t.Fatalf("SoulFingerprint = %q, want the soul the switch delivered", sess.SoulFingerprint)
	}
}

func TestSessionOpenProjectRecordsTheSoulItDelivers(t *testing.T) {
	f := newHomeFixture(t)
	f.h.agents = foldertest.Agents(t, agent.CreateSpec{Name: relaunchAgent, Soul: relaunchSoul, Backend: relaunchAgent}, "")
	if _, err := f.h.needs().create(localCtx(), args("name", "souled", "agent", relaunchAgent)); err != nil {
		t.Fatal(err)
	}
	if _, err := f.st.SetSoulFingerprint("souled", agent.SoulFingerprint("OLD")); err != nil {
		t.Fatal(err)
	}
	if _, err := f.h.needs().openProject(localCtx(), args("name", "souled", "project", "lib")); err != nil {
		t.Fatal(err)
	}
	if sess, _ := f.st.FindSession("souled"); sess.SoulFingerprint != agent.SoulFingerprint(relaunchSoul) {
		t.Fatalf("SoulFingerprint = %q, want the soul delivered with the project", sess.SoulFingerprint)
	}
}
