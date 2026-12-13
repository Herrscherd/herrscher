package host

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/sessiontail"
)

const sessionTailName = "seam"

func newSessionTailFixture(t *testing.T, entries ...state.TranscriptEntry) (*state.State, string) {
	t.Helper()
	st := state.NewState(t.TempDir() + "/s.json")
	if err := st.AddSession(state.Session{Name: sessionTailName, ChannelID: "c", Type: "text"}); err != nil {
		t.Fatal(err)
	}
	partDir := t.TempDir()
	path := state.TranscriptPath(partDir, sessionTailName)
	for _, entry := range entries {
		logCleanup(state.AppendTranscript(path, entry))
	}
	return st, partDir
}

func TestSessionTailHistoryReturnsTheRecordedTurnsInOrder(t *testing.T) {
	st, partDir := newSessionTailFixture(t,
		state.TranscriptEntry{Ts: "2026-12-01T10:00:00Z", Role: "user", Text: "bonjour"},
		state.TranscriptEntry{Ts: "2026-12-01T10:00:05Z", Role: "assistant", Text: "salut"},
	)

	lines, err := sessionTailHistory(st, partDir, sessionTailName, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 2 {
		t.Fatalf("want 2 lines, got %d: %+v", len(lines), lines)
	}
	if lines[0].Kind != sessiontail.KindHuman || lines[0].Text != "bonjour" || lines[0].Session != sessionTailName {
		t.Fatalf("first line wrong: %+v", lines[0])
	}
	if lines[1].Kind != sessiontail.KindDone || lines[1].Text != "salut" || lines[1].Ts != "2026-12-01T10:00:05Z" {
		t.Fatalf("second line wrong: %+v", lines[1])
	}
}

func TestSessionTailHistoryKeepsOnlyTheLastRequestedLines(t *testing.T) {
	st, partDir := newSessionTailFixture(t,
		state.TranscriptEntry{Ts: "t1", Role: "user", Text: "un"},
		state.TranscriptEntry{Ts: "t2", Role: "assistant", Text: "deux"},
		state.TranscriptEntry{Ts: "t3", Role: "user", Text: "trois"},
	)

	lines, err := sessionTailHistory(st, partDir, sessionTailName, "1")
	if err != nil {
		t.Fatal(err)
	}
	if len(lines) != 1 || lines[0].Text != "trois" {
		t.Fatalf("want only the newest line, got %+v", lines)
	}
}

func TestSessionTailHistoryIsEmptyNotNilWithoutTranscript(t *testing.T) {
	st, partDir := newSessionTailFixture(t)

	lines, err := sessionTailHistory(st, partDir, sessionTailName, "")
	if err != nil {
		t.Fatal(err)
	}
	if lines == nil || len(lines) != 0 {
		t.Fatalf("want an empty non-nil slice, got %#v", lines)
	}
}

func TestSessionTailHistoryRefusesAnUnknownSession(t *testing.T) {
	st, partDir := newSessionTailFixture(t)

	_, err := sessionTailHistory(st, partDir, "absente", "")
	var notFound *NotFoundError
	if !errors.As(err, &notFound) {
		t.Fatalf("want a NotFoundError, got %v", err)
	}
}

func TestSessionTailHistoryRefusesLinesOutOfRange(t *testing.T) {
	st, partDir := newSessionTailFixture(t)

	for _, raw := range []string{"0", "-3", "501", "beaucoup"} {
		if _, err := sessionTailHistory(st, partDir, sessionTailName, raw); !errors.Is(err, sessiontail.ErrLines) {
			t.Fatalf("lines %q: want ErrLines, got %v", raw, err)
		}
	}
}
