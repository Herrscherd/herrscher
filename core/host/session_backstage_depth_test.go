package host

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func mustAddSessions(t *testing.T, st *state.State, sessions ...state.Session) {
	t.Helper()
	for idx := range sessions {
		if err := st.AddSessionInSlot(sessions[idx], nil); err != nil {
			t.Fatal(err)
		}
	}
}

func newBackstageStore(t *testing.T) *state.State {
	t.Helper()
	st, err := state.LoadState(filepath.Join(t.TempDir(), "state.json"))
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func openAllBackstage(context.Context, string) error { return nil }

func descendantState(t *testing.T) (*state.State, string) {
	t.Helper()
	st := newBackstageStore(t)
	mustAddSessions(
		t, st,
		state.Session{Person: authz.LocalPersonID, Name: "lead", ChannelID: "c-lead"},
		state.Session{Person: authz.LocalPersonID, Name: "w1", ChannelID: "c-w1", Parent: "lead"},
		state.Session{Person: authz.LocalPersonID, Name: "w1a", ChannelID: "c-w1a", Parent: "w1"},
	)
	return st, t.TempDir()
}

func TestBackstageReachesGrandchildrenAndKeepsReadableOnesWhenAParentIsHidden(t *testing.T) {
	st, partDir := descendantState(t)
	appendBackstage(t, st, partDir, "w1a", transcripts.Entry{Ts: "2026-01-01T10:05:00Z", Role: "user", Text: "brief w1a", From: "w1", Genre: exchange.Brief})

	all := &sessionTable{readAdmission: openAllBackstage}
	view, err := backstageFor(context.Background(), st, partDir, all, "lead", 10)
	if err != nil {
		t.Fatalf("backstageFor: %v", err)
	}
	if len(view.Entries) != 1 || view.Entries[0].To != "w1a" || view.Hidden {
		t.Fatalf("view = %+v, want the grandchild's exchange and nothing hidden", view)
	}

	onlyW1Hidden := &sessionTable{readAdmission: func(_ context.Context, session string) error {
		if session == "w1" {
			return &accessDeniedError{Reason: "w1"}
		}
		return nil
	}}
	view, err = backstageFor(context.Background(), st, partDir, onlyW1Hidden, "lead", 10)
	if err != nil {
		t.Fatalf("backstageFor: %v", err)
	}
	if !view.Hidden || len(view.Entries) != 1 || view.Entries[0].To != "w1a" {
		t.Fatalf("view = %+v, want the readable grandchild kept beside the hidden child", view)
	}
}

func TestBackstageStopsOnACycleOfParents(t *testing.T) {
	st := newBackstageStore(t)
	mustAddSessions(
		t, st,
		state.Session{Person: authz.LocalPersonID, Name: "x", ChannelID: "c-x", Parent: "y"},
		state.Session{Person: authz.LocalPersonID, Name: "y", ChannelID: "c-y", Parent: "x"},
	)
	sessions := &sessionTable{readAdmission: openAllBackstage}
	if _, err := backstageFor(context.Background(), st, t.TempDir(), sessions, "x", 10); err != nil {
		t.Fatalf("backstageFor on a cycle: %v", err)
	}
}

func TestBackstageDoesNotReadALiveSessionThatReusesAClosedName(t *testing.T) {
	st := newBackstageStore(t)
	partDir := t.TempDir()
	mustAddSessions(
		t, st,
		state.Session{Person: authz.LocalPersonID, Name: "lead", ChannelID: "c-lead", ClosedAgents: []state.ClosedAgent{{Name: "w2", Transcript: "w2.closed-1"}}},
		state.Session{Person: authz.LocalPersonID, Name: "autre", ChannelID: "c-autre"},
		state.Session{Person: authz.LocalPersonID, Name: "w2", ChannelID: "c-w2", Parent: "autre"},
	)
	appendBackstage(t, st, partDir, "w2.closed-1", transcripts.Entry{Ts: "2026-01-01T10:00:00Z", Role: "user", Text: "ancien", From: "lead", Genre: exchange.Brief})
	appendBackstage(t, st, partDir, "w2", transcripts.Entry{Ts: "2026-01-01T10:01:00Z", Role: "user", Text: "nouveau", From: "autre", Genre: exchange.Brief})

	sessions := &sessionTable{readAdmission: openAllBackstage}
	view, err := backstageFor(context.Background(), st, partDir, sessions, "lead", 10)
	if err != nil {
		t.Fatalf("backstageFor: %v", err)
	}
	if len(view.Entries) != 1 || view.Entries[0].Text != "ancien" {
		t.Fatalf("view = %+v, want only the closed agent's own archive", view)
	}
}

func TestBackstageOrdersSubSecondStampsByParsedTime(t *testing.T) {
	st, partDir := descendantState(t)
	appendBackstage(t, st, partDir, "w1", transcripts.Entry{Ts: "2026-01-01T10:00:00.50001Z", Role: "user", Text: "second", From: "lead", Genre: exchange.Brief})
	appendBackstage(t, st, partDir, "w1a", transcripts.Entry{Ts: "2026-01-01T10:00:00.5Z", Role: "user", Text: "premier", From: "w1", Genre: exchange.Report})

	sessions := &sessionTable{readAdmission: openAllBackstage}
	view, err := backstageFor(context.Background(), st, partDir, sessions, "lead", 10)
	if err != nil {
		t.Fatalf("backstageFor: %v", err)
	}
	if len(view.Entries) != 2 || view.Entries[0].Text != "premier" || view.Entries[1].Text != "second" {
		t.Fatalf("entries = %+v, want the half second before the later sub-second stamp", view.Entries)
	}
}

func TestBackstageReportsUnreadableLinesOfTheScannedTail(t *testing.T) {
	st := newBackstageStore(t)
	partDir := t.TempDir()
	mustAddSessions(t, st, state.Session{Person: authz.LocalPersonID, Name: "lead", ChannelID: "c-lead"})
	appendBackstage(t, st, partDir, "lead", transcripts.Entry{Ts: "2026-01-01T10:00:00Z", Role: "user", Text: "un", From: "w1", Genre: exchange.Brief})
	appendBackstage(t, st, partDir, "lead", transcripts.Entry{Ts: "2026-01-01T10:01:00Z", Role: "user", Text: "deux", From: "w1", Genre: exchange.Brief})
	appendRawLine(t, transcripts.Path(partDir, "lead"), "pas du json")

	sessions := &sessionTable{readAdmission: openAllBackstage}
	view, err := backstageFor(context.Background(), st, partDir, sessions, "lead", 2)
	if err != nil {
		t.Fatalf("backstageFor: %v", err)
	}
	if len(view.Entries) != 2 || view.Entries[0].Text != "un" || view.Entries[1].Text != "deux" {
		t.Fatalf("entries = %+v, want the two exchanges before the damaged line", view.Entries)
	}
	if view.Unreadable != 1 {
		t.Fatalf("unreadable = %d, want 1", view.Unreadable)
	}
}

func appendRawLine(t *testing.T, path, line string) {
	t.Helper()
	existing, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(existing, []byte(line+"\n")...), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestBackstageLetsAnOrdinaryAdmissionErrorPropagate(t *testing.T) {
	st, partDir := backstageState(t)
	boom := errors.New("autorisation indisponible")
	sessions := &sessionTable{readAdmission: func(context.Context, string) error { return boom }}

	if _, err := backstageFor(context.Background(), st, partDir, sessions, "lead", 10); !errors.Is(err, boom) {
		t.Fatalf("backstageFor error = %v, want the ordinary admission error", err)
	}
}

func TestBackstageWithoutAnAdmissionHidesEverything(t *testing.T) {
	st, partDir := backstageState(t)

	view, err := backstageFor(context.Background(), st, partDir, &sessionTable{}, "lead", 10)
	if err != nil {
		t.Fatalf("backstageFor: %v", err)
	}
	if !view.Hidden || len(view.Entries) != 0 {
		t.Fatalf("view = %+v, want nothing read and hidden true", view)
	}
}
