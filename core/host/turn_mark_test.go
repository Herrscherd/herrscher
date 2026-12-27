package host

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/turn"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/warntest"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func newMarkHub(t *testing.T, partDir string, sess state.Session) (*hub, *state.State) {
	t.Helper()
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(sess, nil); err != nil {
		t.Fatal(err)
	}
	return testHub(t, &hub{messages: clitext.NewMessages(), warnings: io.Discard, st: st, partDir: partDir, infos: testInfos(st, partDir), live: make(map[string]liveSession)}), st
}

func TestRestartWithResumeDoesNotAnnounceTheMarkOfTheOldConversation(t *testing.T) {
	name := "restore-" + turn.NewID()
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: name, ResumeToken: "old", InterruptedTurn: "turn-1", Incarnation: "incarnation"}, nil); err != nil {
		t.Fatal(err)
	}
	partDir := t.TempDir()
	h := newHub(st, nil, nil, partDir, nil, nil, testApprovals(t), newSessionTable(clitext.NewMessages(), nil, nil), config.PluginWritesAllow, withWarnings(io.Discard))
	h.runtime = isolatedRuntimeDir(t)
	h.startBridge = func(state.Session, time.Duration) error { return nil }

	if err := h.RestartWithResume(name, "new"); err != nil {
		t.Fatalf("RestartWithResume: %v", err)
	}
	if entries := transcripts.Read(discardLogger(), transcripts.Path(partDir, name), 10); len(entries) != 0 {
		t.Fatalf("transcript = %+v after a restore, want no notice of the old conversation", entries)
	}
	sess, _ := st.FindSession(name)
	if sess.InterruptedTurn != "" {
		t.Fatalf("mark = %q after a restore, want cleared", sess.InterruptedTurn)
	}
	if sess.ResumeToken != "new" {
		t.Fatalf("resume token = %q, want the restored one", sess.ResumeToken)
	}
}

func hubWarningInto(t *testing.T, st *state.State, partDir string, warnings *warntest.Buffer) *hub {
	t.Helper()
	h := newHub(st, nil, nil, partDir, nil, nil, testApprovals(t), newSessionTable(clitext.NewMessages(), nil, nil), config.PluginWritesAllow, withWarnings(warnings))
	h.runtime = isolatedRuntimeDir(t)
	h.startBridge = func(state.Session, time.Duration) error { return nil }
	return h
}

func TestResumeOfAnArchivedSessionAnnouncesItsMark(t *testing.T) {
	name := "archived-" + turn.NewID()
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: name, Archived: true, InterruptedTurn: "turn-1", Incarnation: "incarnation"}, nil); err != nil {
		t.Fatal(err)
	}
	partDir := t.TempDir()
	h := hubWarningInto(t, st, partDir, &warntest.Buffer{})
	if err := h.Resume(name); err != nil {
		t.Fatalf("Resume: %v", err)
	}
	entries := transcripts.Read(discardLogger(), transcripts.Path(partDir, name), 10)
	if len(entries) != 1 || entries[0].Kind != "turn_interrupted" {
		t.Fatalf("transcript = %+v, want the interruption notice at revive", entries)
	}
}

func TestTurnEndWarnsWithTheReviewKeyWhenTheReviewCannotFail(t *testing.T) {
	st := runningReviewState(t)
	if err := os.Remove(st.Path()); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(st.Path(), 0o700); err != nil {
		t.Fatal(err)
	}
	warnings := &warntest.Buffer{}
	h := hubWarningInto(t, st, t.TempDir(), warnings)
	reviewer, _ := st.FindSession(reviewerSession)
	h.liveSink(reviewer).Marks.Finished("turn-1", "")
	awaitSinkQuiet(t, h.sink)
	want, err := h.messages.Text(h.sessionLanguageSource(reviewerSession)(), clitext.WarnSessionReviewFailed, map[string]any{clitext.ParamName: reviewerSession})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(warnings.String(), want) {
		t.Fatalf("warnings = %q, want the review warning %q", warnings.String(), want)
	}
}
