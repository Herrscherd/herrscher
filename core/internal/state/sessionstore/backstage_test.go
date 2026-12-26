package sessionstore_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/backstage"
	"github.com/Herrscherd/herrscher/core/internal/session/exchange"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func backstageOver(t *testing.T, sessions ...state.Session) sessionstore.Backstage {
	t.Helper()
	store := state.NewState(filepath.Join(t.TempDir(), "state.json"))
	for idx := range sessions {
		if err := store.AddSessionInSlot(sessions[idx], nil); err != nil {
			t.Fatal(err)
		}
	}
	return sessionstore.Backstage{Store: store, Journals: t.TempDir()}
}

func TestBackstageFindsThePersonAndTheArchivedSubAgents(t *testing.T) {
	record := backstageOver(
		t,
		state.Session{Name: "lead", Person: authz.LocalPersonID, ChannelID: "c-lead", ClosedAgents: []state.ClosedAgent{
			{Name: "w2", Transcript: "w2.closed-1", Person: "sam"},
			{Name: "w3"},
		}},
		state.Session{Name: "w1", Person: authz.LocalPersonID, ChannelID: "c-w1", Parent: "lead"},
	)

	session, found := record.Find("lead")
	if !found || session.Person != authz.LocalPersonID {
		t.Fatalf("session = %+v, %v, want the person of lead", session, found)
	}
	if want := []backstage.Closed{{Name: "w2", Transcript: "w2.closed-1", Person: "sam"}}; !slices.Equal(session.Closed, want) {
		t.Fatalf("closed = %+v, want only the agent that left a transcript %+v", session.Closed, want)
	}
	if children := record.Children("lead"); !slices.Equal(children, []string{"w1"}) {
		t.Fatalf("children = %v, want w1", children)
	}
	if _, found := record.Find("absent"); found {
		t.Fatal("an unknown session was found")
	}
}

func TestBackstageExchangesAreTheNewestEntriesOfOtherSessions(t *testing.T) {
	record := backstageOver(t)
	path := transcripts.Path(record.Journals, "lead")
	for _, entry := range []transcripts.Entry{
		{Ts: "2026-01-01T10:00:00Z", Role: "user", Text: "un", From: "w1", Genre: exchange.Brief},
		{Ts: "2026-01-01T10:01:00Z", Role: "user", Text: "deux", From: "w1", Genre: exchange.Brief},
		{Ts: "2026-01-01T10:02:00Z", Role: "user", Text: "question libre"},
		{Ts: "2026-01-01T10:03:00Z", Role: "user", Text: "trois", From: "w1", Genre: exchange.Report},
	} {
		if err := transcripts.Append(record.Store.Log(), path, entry); err != nil {
			t.Fatal(err)
		}
	}
	appendDamagedLine(t, path)

	entries, unreadable := record.Exchanges("lead", 2)
	if len(entries) != 2 || entries[0].Text != "deux" || entries[1].Text != "trois" {
		t.Fatalf("entries = %+v, want the two newest exchanges, without the operator's message", entries)
	}
	if unreadable != 1 {
		t.Fatalf("unreadable = %d, want 1", unreadable)
	}
	if every, _ := record.Exchanges("lead", 0); len(every) != 3 {
		t.Fatalf("entries = %+v, want the three exchanges", every)
	}
}

func appendDamagedLine(t *testing.T, path string) {
	t.Helper()
	journal, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := journal.WriteString("pas du json\n"); err != nil {
		t.Fatal(err)
	}
	if err := journal.Close(); err != nil {
		t.Fatal(err)
	}
}
