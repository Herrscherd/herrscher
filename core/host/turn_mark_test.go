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
	"github.com/Herrscherd/herrscher/core/internal/testsupport/statesavestest"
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

func TestAnnounceInterruptedTurnAppendsNoticeAndClearsMark(t *testing.T) {
	partDir := t.TempDir()
	h, st := newMarkHub(t, partDir, state.Session{Person: authz.LocalPersonID, Name: "main", InterruptedTurn: "turn-1"})
	h.announceInterruptedTurn(state.Session{Person: authz.LocalPersonID, Name: "main", InterruptedTurn: "turn-1"})

	entries := transcripts.Read(discardLogger(), transcripts.Path(partDir, "main"), 10)
	if len(entries) != 1 || entries[0].Role != "notice" || entries[0].Kind != "turn_interrupted" || entries[0].Text != "" {
		t.Fatalf("transcript = %+v, want one turn_interrupted notice", entries)
	}
	if got, _ := st.FindSession("main"); got.InterruptedTurn != "" {
		t.Fatalf("mark = %q after announce, want cleared", got.InterruptedTurn)
	}
}

func TestAnnounceInterruptedTurnWithoutMarkWritesNothing(t *testing.T) {
	partDir := t.TempDir()
	h, _ := newMarkHub(t, partDir, state.Session{Person: authz.LocalPersonID, Name: "main"})
	h.announceInterruptedTurn(state.Session{Person: authz.LocalPersonID, Name: "main"})

	if entries := transcripts.Read(discardLogger(), transcripts.Path(partDir, "main"), 10); len(entries) != 0 {
		t.Fatalf("transcript = %+v, want nothing without a mark", entries)
	}
}

func TestAnnounceInterruptedTurnKeepsMarkWhenTranscriptFails(t *testing.T) {
	blocked := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(blocked, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	h, st := newMarkHub(t, blocked, state.Session{Person: authz.LocalPersonID, Name: "main", InterruptedTurn: "turn-1"})
	h.announceInterruptedTurn(state.Session{Person: authz.LocalPersonID, Name: "main", InterruptedTurn: "turn-1"})

	if got, _ := st.FindSession("main"); got.InterruptedTurn != "turn-1" {
		t.Fatalf("mark = %q after a failed announce, want kept for the next start", got.InterruptedTurn)
	}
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

func stateFailingAfter(t *testing.T, sess state.Session) *state.State {
	t.Helper()
	path := filepath.Join(t.TempDir(), "state.json")
	st := state.NewState(path)
	if err := st.AddSessionInSlot(sess, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(path, 0o700); err != nil {
		t.Fatal(err)
	}
	return st
}

func hubWarningInto(t *testing.T, st *state.State, partDir string, warnings *warntest.Buffer) *hub {
	t.Helper()
	h := newHub(st, nil, nil, partDir, nil, nil, testApprovals(t), newSessionTable(clitext.NewMessages(), nil, nil), config.PluginWritesAllow, withWarnings(warnings))
	h.runtime = isolatedRuntimeDir(t)
	h.startBridge = func(state.Session, time.Duration) error { return nil }
	return h
}

func TestKeepResumeTokenWarnsOnceWhenItCannotPersist(t *testing.T) {
	warnings := &warntest.Buffer{}
	st := stateFailingAfter(t, state.Session{Person: authz.LocalPersonID, Name: "main"})
	h := hubWarningInto(t, st, t.TempDir(), warnings)
	h.keepResumeToken("main", "tok")
	awaitSinkQuiet(t, h.sink)
	if n := strings.Count(warnings.String(), "\n"); n != 1 || !strings.Contains(warnings.String(), `"main"`) {
		t.Fatalf("warnings = %q, want exactly one line naming the session", warnings.String())
	}
}

func TestOpenTurnMarkWarnsWhenItCannotWrite(t *testing.T) {
	warnings := &warntest.Buffer{}
	st := stateFailingAfter(t, state.Session{Person: authz.LocalPersonID, Name: "main"})
	h := hubWarningInto(t, st, t.TempDir(), warnings)
	h.openTurnMark("main", "turn-1")
	awaitSinkQuiet(t, h.sink)
	if n := strings.Count(warnings.String(), "\n"); n != 1 || !strings.Contains(warnings.String(), `"main"`) {
		t.Fatalf("warnings = %q, want exactly one line naming the session", warnings.String())
	}
}

func TestAnnounceInterruptedTurnWarnsWhenTheMarkCannotBeCleared(t *testing.T) {
	warnings := &warntest.Buffer{}
	st := stateFailingAfter(t, state.Session{Person: authz.LocalPersonID, Name: "main", InterruptedTurn: "turn-1"})
	partDir := t.TempDir()
	h := hubWarningInto(t, st, partDir, warnings)
	h.announceInterruptedTurn(state.Session{Person: authz.LocalPersonID, Name: "main", InterruptedTurn: "turn-1"})
	if entries := transcripts.Read(discardLogger(), transcripts.Path(partDir, "main"), 10); len(entries) != 1 {
		t.Fatalf("transcript = %+v, want the notice written once", entries)
	}
	awaitSinkQuiet(t, h.sink)
	if n := strings.Count(warnings.String(), "\n"); n != 1 || !strings.Contains(warnings.String(), `"main"`) {
		t.Fatalf("warnings = %q, want exactly one line naming the session", warnings.String())
	}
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

func TestFailedClearOfAFinishedTurnAnnouncesNothingAtRestart(t *testing.T) {
	warnings := &warntest.Buffer{}
	path := filepath.Join(t.TempDir(), "state.json")
	st := state.NewState(path)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "main"}, nil); err != nil {
		t.Fatal(err)
	}
	partDir := t.TempDir()
	h := hubWarningInto(t, st, partDir, warnings)
	h.openTurnMark("main", "turn-1")
	h.markTurnFinished("main", "turn-1", "")
	statesavestest.Block(t, path)
	h.clearTurnMark("main", "turn-1")
	awaitSinkQuiet(t, h.sink)
	statesavestest.Unblock(t, path)

	if got, _ := st.FindSession("main"); got.InterruptedTurn != "turn-1" || got.FinishedTurn != "turn-1" {
		t.Fatalf("mark = %q, finished = %q after a failed clear, want both restored", got.InterruptedTurn, got.FinishedTurn)
	}
	if n := strings.Count(warnings.String(), "\n"); n != 1 || !strings.Contains(warnings.String(), `"main"`) {
		t.Fatalf("warnings = %q, want exactly one line naming the session", warnings.String())
	}

	restarted, err := state.LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	startWarnings := &warntest.Buffer{}
	next := hubWarningInto(t, restarted, partDir, startWarnings)
	sess, _ := restarted.FindSession("main")
	next.announceInterruptedTurn(sess)
	awaitSinkQuiet(t, next.sink)
	if entries := transcripts.Read(discardLogger(), transcripts.Path(partDir, "main"), 10); len(entries) != 0 {
		t.Fatalf("transcript = %+v after a restart, want no notice for the finished turn-1", entries)
	}
	if startWarnings.String() != "" {
		t.Fatalf("warnings = %q after a restart, want none", startWarnings.String())
	}
	if got, _ := restarted.FindSession("main"); got.InterruptedTurn != "" {
		t.Fatalf("mark = %q after the restart, want cleared", got.InterruptedTurn)
	}
}

func TestAnnounceInterruptedTurnIsNotRepeatedWhenLaterTurnsFillTheTranscript(t *testing.T) {
	partDir := t.TempDir()
	h, st := newMarkHub(t, partDir, state.Session{Person: authz.LocalPersonID, Name: "main", InterruptedTurn: "turn-1"})
	path := transcripts.Path(partDir, "main")
	if err := transcripts.Append(discardLogger(), path, interruptedTurnEntry("turn-1")); err != nil {
		t.Fatal(err)
	}
	for range 150 {
		if err := transcripts.Append(discardLogger(), path, transcripts.Entry{Ts: "t", Role: "assistant", Text: strings.Repeat("x", 1024)}); err != nil {
			t.Fatal(err)
		}
	}
	h.announceInterruptedTurn(state.Session{Person: authz.LocalPersonID, Name: "main", InterruptedTurn: "turn-1"})

	notices := 0
	for _, entry := range transcripts.Read(discardLogger(), path, 0) {
		if entry.Kind == transcripts.KindTurnInterrupted && entry.TurnID == "turn-1" {
			notices++
		}
	}
	if notices != 1 {
		t.Fatalf("%d interruption notices for turn-1, want the one already written", notices)
	}
	if got, _ := st.FindSession("main"); got.InterruptedTurn != "" {
		t.Fatalf("mark = %q after announce, want cleared", got.InterruptedTurn)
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
	h.markTurnFinishedOf(reviewer, "turn-1", "")
	awaitSinkQuiet(t, h.sink)
	want, err := h.messages.Text(h.sessionLanguageSource(reviewerSession)(), clitext.WarnSessionReviewFailed, map[string]any{clitext.ParamName: reviewerSession})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(warnings.String(), want) {
		t.Fatalf("warnings = %q, want the review warning %q", warnings.String(), want)
	}
}

func TestOpeningATurnClearsTheTaskDoneOfTheLastOne(t *testing.T) {
	h, st := newMarkHub(t, t.TempDir(), state.Session{Person: authz.LocalPersonID, Name: "main", TaskDone: true})
	h.openTurnMark("main", "turn-2")
	if got, _ := st.FindSession("main"); got.TaskDone {
		t.Fatal("task done survived into the next turn")
	}
}
