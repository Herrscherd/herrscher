package trail_test

import (
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/internal/session/participants"
	"github.com/Herrscherd/herrscher/core/internal/session/record"
	"github.com/Herrscherd/herrscher/core/internal/session/trail"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/statesavestest"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

type warning struct {
	session string
	key     clitext.Key
}

func quiet() *slog.Logger {
	return slog.New(slog.DiscardHandler)
}

func trailOver(st *state.State, folder string, warned *[]warning) *trail.Trail {
	return trail.New(trail.Needs{
		Store:  sessionstore.Trails{State: st},
		Folder: folder,
		Writes: inflight.NewWrites(time.Second),
		Warn: func(session string, _ error, key clitext.Key, _ clitext.Params) {
			*warned = append(*warned, warning{session: session, key: key})
		},
		Now: func() time.Time { return time.Unix(1_700_000_000, 0) },
		Log: quiet(),
	})
}

func opened(t *testing.T, folder string, sess state.Session) (*trail.Trail, *state.State) {
	t.Helper()
	st := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	sess.Person = authz.LocalPersonID
	sess.Name = "main"
	if err := st.AddSessionInSlot(sess, nil); err != nil {
		t.Fatal(err)
	}
	var warned []warning
	return trailOver(st, folder, &warned), st
}

func announce(st *state.State, left *trail.Trail) {
	sess, _ := st.FindSession("main")
	left.Announce("main", sessionstore.MarksOf(sess))
}

func requireOneWarning(t *testing.T, warned []warning, key clitext.Key) {
	t.Helper()
	if want := []warning{{session: "main", key: key}}; !slices.Equal(warned, want) {
		t.Fatalf("warnings = %v, want %v", warned, want)
	}
}

func TestAnnounceInterruptedTurnAppendsNoticeAndClearsMark(t *testing.T) {
	partDir := t.TempDir()
	left, st := opened(t, partDir, state.Session{InterruptedTurn: "turn-1"})
	announce(st, left)

	entries := transcripts.Read(quiet(), transcripts.Path(partDir, "main"), 10)
	if len(entries) != 1 || entries[0].Role != "notice" || entries[0].Kind != "turn_interrupted" || entries[0].Text != "" {
		t.Fatalf("transcript = %+v, want one turn_interrupted notice", entries)
	}
	if got, _ := st.FindSession("main"); got.InterruptedTurn != "" {
		t.Fatalf("mark = %q after announce, want cleared", got.InterruptedTurn)
	}
}

func TestAnnounceInterruptedTurnWithoutMarkWritesNothing(t *testing.T) {
	partDir := t.TempDir()
	left, st := opened(t, partDir, state.Session{})
	announce(st, left)

	if entries := transcripts.Read(quiet(), transcripts.Path(partDir, "main"), 10); len(entries) != 0 {
		t.Fatalf("transcript = %+v, want nothing without a mark", entries)
	}
}

func TestAnnounceInterruptedTurnKeepsMarkWhenTranscriptFails(t *testing.T) {
	blocked := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(blocked, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	left, st := opened(t, blocked, state.Session{InterruptedTurn: "turn-1"})
	announce(st, left)

	if got, _ := st.FindSession("main"); got.InterruptedTurn != "turn-1" {
		t.Fatalf("mark = %q after a failed announce, want kept for the next start", got.InterruptedTurn)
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

func TestKeepResumeTokenWarnsOnceWhenItCannotPersist(t *testing.T) {
	var warned []warning
	st := stateFailingAfter(t, state.Session{Person: authz.LocalPersonID, Name: "main"})
	left := trailOver(st, t.TempDir(), &warned)
	left.KeepToken("main", "tok")
	requireOneWarning(t, warned, clitext.WarnSessionResumeToken)
}

func TestOpenTurnMarkWarnsWhenItCannotWrite(t *testing.T) {
	var warned []warning
	st := stateFailingAfter(t, state.Session{Person: authz.LocalPersonID, Name: "main"})
	left := trailOver(st, t.TempDir(), &warned)
	left.Open("main", "turn-1")
	requireOneWarning(t, warned, clitext.WarnSessionTurnMarkSet)
}

func TestAnnounceInterruptedTurnWarnsWhenTheMarkCannotBeCleared(t *testing.T) {
	var warned []warning
	st := stateFailingAfter(t, state.Session{Person: authz.LocalPersonID, Name: "main", InterruptedTurn: "turn-1"})
	partDir := t.TempDir()
	left := trailOver(st, partDir, &warned)
	announce(st, left)
	if entries := transcripts.Read(quiet(), transcripts.Path(partDir, "main"), 10); len(entries) != 1 {
		t.Fatalf("transcript = %+v, want the notice written once", entries)
	}
	requireOneWarning(t, warned, clitext.WarnSessionTurnMarkClear)
}

func TestFailedClearOfAFinishedTurnAnnouncesNothingAtRestart(t *testing.T) {
	var warned []warning
	path := filepath.Join(t.TempDir(), "state.json")
	st := state.NewState(path)
	if err := st.AddSessionInSlot(state.Session{Person: authz.LocalPersonID, Name: "main"}, nil); err != nil {
		t.Fatal(err)
	}
	partDir := t.TempDir()
	left := trailOver(st, partDir, &warned)
	left.Open("main", "turn-1")
	left.Finish(trail.Run{Session: "main"}, "turn-1", "")
	statesavestest.Block(t, path)
	left.Settle("main", "turn-1")
	statesavestest.Unblock(t, path)

	if got, _ := st.FindSession("main"); got.InterruptedTurn != "turn-1" || got.FinishedTurn != "turn-1" {
		t.Fatalf("mark = %q, finished = %q after a failed clear, want both restored", got.InterruptedTurn, got.FinishedTurn)
	}
	requireOneWarning(t, warned, clitext.WarnSessionTurnMarkClear)

	restarted, err := state.LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	var startWarned []warning
	next := trailOver(restarted, partDir, &startWarned)
	announce(restarted, next)
	if entries := transcripts.Read(quiet(), transcripts.Path(partDir, "main"), 10); len(entries) != 0 {
		t.Fatalf("transcript = %+v after a restart, want no notice for the finished turn-1", entries)
	}
	if len(startWarned) != 0 {
		t.Fatalf("warnings = %v after a restart, want none", startWarned)
	}
	if got, _ := restarted.FindSession("main"); got.InterruptedTurn != "" {
		t.Fatalf("mark = %q after the restart, want cleared", got.InterruptedTurn)
	}
}

func TestAnnounceInterruptedTurnIsNotRepeatedWhenLaterTurnsFillTheTranscript(t *testing.T) {
	partDir := t.TempDir()
	left, st := opened(t, partDir, state.Session{InterruptedTurn: "turn-1"})
	path := transcripts.Path(partDir, "main")
	if err := transcripts.Append(quiet(), path, trail.EntryOf(record.Interruption("turn-1", time.Unix(1_700_000_000, 0)))); err != nil {
		t.Fatal(err)
	}
	for range 150 {
		if err := transcripts.Append(quiet(), path, transcripts.Entry{Ts: "t", Role: "assistant", Text: strings.Repeat("x", 1024)}); err != nil {
			t.Fatal(err)
		}
	}
	announce(st, left)

	notices := 0
	for _, entry := range transcripts.Read(quiet(), path, 0) {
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

func TestOpeningATurnClearsTheTaskDoneOfTheLastOne(t *testing.T) {
	left, st := opened(t, t.TempDir(), state.Session{TaskDone: true})
	left.Open("main", "turn-2")
	if got, _ := st.FindSession("main"); got.TaskDone {
		t.Fatal("task done survived into the next turn")
	}
}

func TestOpenTurnMarkAnnouncesAStaleTurnBeforeReplacingIt(t *testing.T) {
	partDir := t.TempDir()
	left, st := opened(t, partDir, state.Session{InterruptedTurn: "turn-1"})
	left.Open("main", "turn-2")

	entries := transcripts.Read(quiet(), transcripts.Path(partDir, "main"), 10)
	if len(entries) != 1 || entries[0].Kind != transcripts.KindTurnInterrupted || entries[0].TurnID != "turn-1" {
		t.Fatalf("transcript = %+v, want the notice of the stale turn-1", entries)
	}
	if got, _ := st.FindSession("main"); got.InterruptedTurn != "turn-2" {
		t.Fatalf("mark = %q, want turn-2", got.InterruptedTurn)
	}
}

func TestOpenTurnMarkKeepsTheStaleMarkWhenItsNoticeIsRefused(t *testing.T) {
	blocked := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(blocked, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	left, st := opened(t, blocked, state.Session{InterruptedTurn: "turn-1"})
	left.Open("main", "turn-2")

	if got, _ := st.FindSession("main"); got.InterruptedTurn != "turn-1" {
		t.Fatalf("mark = %q, want the stale turn-1 kept until its notice is written", got.InterruptedTurn)
	}
}

func TestStaleNoticeIsWrittenOnceWhenALaterOpenCanWrite(t *testing.T) {
	blocked := filepath.Join(t.TempDir(), "transcripts")
	if err := os.WriteFile(blocked, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	left, st := opened(t, blocked, state.Session{InterruptedTurn: "turn-1"})
	left.Open("main", "turn-2")
	if err := os.Remove(blocked); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(blocked, 0o700); err != nil {
		t.Fatal(err)
	}
	left.Open("main", "turn-3")
	left.Open("main", "turn-4")

	var notices int
	for _, e := range transcripts.Read(quiet(), transcripts.Path(blocked, "main"), 10) {
		if e.Kind == transcripts.KindTurnInterrupted && e.TurnID == "turn-1" {
			notices++
		}
	}
	if notices != 1 {
		t.Fatalf("turn-1 notices = %d, want exactly one", notices)
	}
	if got, _ := st.FindSession("main"); got.InterruptedTurn != "turn-4" {
		t.Fatalf("mark = %q, want turn-4", got.InterruptedTurn)
	}
}

func TestStaleNoticeSurvivesTheSettlingOfTheTurnThatCouldNotOpen(t *testing.T) {
	blocked := filepath.Join(t.TempDir(), "transcripts")
	if err := os.WriteFile(blocked, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	left, _ := opened(t, blocked, state.Session{InterruptedTurn: "turn-1"})
	left.Open("main", "turn-2")
	if err := os.Remove(blocked); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(blocked, 0o700); err != nil {
		t.Fatal(err)
	}
	left.Settle("main", "turn-2")
	left.Open("main", "turn-3")

	entries := transcripts.Read(quiet(), transcripts.Path(blocked, "main"), 10)
	if len(entries) != 1 || entries[0].Kind != transcripts.KindTurnInterrupted || entries[0].TurnID != "turn-1" {
		t.Fatalf("transcript = %+v, want the notice of the stale turn-1 after turn-2 settles", entries)
	}
}

func TestALateTurnEndOnTheOldAccountDoesNotRewriteTheCarriedToken(t *testing.T) {
	left, st := opened(t, t.TempDir(), state.Session{Vendor: "banyan", Account: "perso", ResumeToken: "old"})
	origin, _ := st.FindSession("main")
	if _, err := st.SetAccountCarried("main", state.AccountRecord{Host: origin.Host, Account: origin.Account, ResumeToken: origin.ResumeToken}, "pro", "carried"); err != nil {
		t.Fatal(err)
	}

	left.Finish(sessionstore.RunOf(origin), "turn-1", "late-old")
	left.Interrupt(sessionstore.RunOf(origin), "late-old")

	if got, _ := st.FindSession("main"); got.ResumeToken != "carried" {
		t.Fatalf("ResumeToken = %q; a turn that ended on the old account must not rewrite the carried token", got.ResumeToken)
	}
}

func TestALateTurnEndOnTheSameRunStillKeepsItsToken(t *testing.T) {
	left, st := opened(t, t.TempDir(), state.Session{Vendor: "banyan", Account: "perso", ResumeToken: "old"})
	origin, _ := st.FindSession("main")

	left.Interrupt(sessionstore.RunOf(origin), "fresh")

	if got, _ := st.FindSession("main"); got.ResumeToken != "fresh" {
		t.Fatalf("ResumeToken = %q; a turn on the unchanged run must keep its token", got.ResumeToken)
	}
}

func TestATurnCutWithoutATokenKeepsTheLastOne(t *testing.T) {
	left, st := opened(t, t.TempDir(), state.Session{ResumeToken: "old"})
	origin, _ := st.FindSession("main")

	left.Interrupt(sessionstore.RunOf(origin), "")

	if got, _ := st.FindSession("main"); got.ResumeToken != "old" {
		t.Fatalf("ResumeToken = %q, want the one of the last turn", got.ResumeToken)
	}
}

func TestAPersonWhoJoinsIsListedOnce(t *testing.T) {
	folder := t.TempDir()
	left, _ := opened(t, folder, state.Session{})

	left.Joined("main", "sam")
	left.Joined("main", "sam")

	if got := participants.Read(quiet(), participants.Path(folder, "main")); !slices.Equal(got, []string{"sam"}) {
		t.Fatalf("participants = %v, want sam once", got)
	}
}

func TestThePinnedProjectIsKeptAndItsRefusalIsTold(t *testing.T) {
	left, st := opened(t, t.TempDir(), state.Session{})
	left.Pin("main", "orchard")
	if got, _ := st.FindSession("main"); !got.ProjectPinned || got.MemoryProject != "orchard" {
		t.Fatalf("pinned = %t, project = %q, want orchard pinned", got.ProjectPinned, got.MemoryProject)
	}

	var warned []warning
	broken := trailOver(stateFailingAfter(t, state.Session{Person: authz.LocalPersonID, Name: "main"}), t.TempDir(), &warned)
	broken.Pin("main", "orchard")
	requireOneWarning(t, warned, clitext.WarnSessionProjectPin)
}

func TestWritesUnderAnotherGroupAreCountedThere(t *testing.T) {
	st := stateFailingAfter(t, state.Session{Person: authz.LocalPersonID, Name: "main"})
	usual, apart := inflight.NewWrites(time.Second), inflight.NewWrites(time.Second)
	var pending []int
	left := trail.New(trail.Needs{
		Store:  sessionstore.Trails{State: st},
		Folder: t.TempDir(),
		Writes: usual,
		Warn: func(string, error, clitext.Key, clitext.Params) {
			pending = append(pending, usual.Pending(), apart.Pending())
		},
		Now: time.Now,
		Log: quiet(),
	})

	left.Pin("main", "orchard")
	left.Under(apart).Pin("main", "orchard")

	if want := []int{1, 0, 0, 1}; !slices.Equal(pending, want) {
		t.Fatalf("writes running in the usual group then in the other one = %v, want %v", pending, want)
	}
}
