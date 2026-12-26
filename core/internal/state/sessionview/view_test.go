package sessionview_test

import (
	"log/slog"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/session/participants"
	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func TestAnEntryShowsTheChannelAndThePullRequest(t *testing.T) {
	entries := newRig(t, state.Session{
		Name: "alpha", Type: "text", ChannelID: "c1", PullRequest: 42, PullRequestState: contracts.PullRequestOpen, PullRequestDraft: true,
	}).view().Entries()
	want := []roster.Entry{{
		Name: "alpha", Type: "text", Channel: "#c1", PullRequest: roster.PullRequest{Number: 42, State: contracts.PullRequestOpen, Draft: true},
	}}
	if !slices.Equal(entries, want) {
		t.Fatalf("entries = %+v, want %+v", entries, want)
	}
}

func TestParticipantsAreThoseTheJournalNames(t *testing.T) {
	built := newRig(t, state.Session{Name: "demo"})
	if got := built.view().Participants("demo"); len(got) != 0 {
		t.Fatalf("participants = %v, want none before anybody wrote", got)
	}
	for _, id := range []string{"h1", "h2"} {
		if _, err := participants.Append(slog.New(slog.DiscardHandler), participants.Path(built.journals, "demo"), id); err != nil {
			t.Fatal(err)
		}
	}
	if got := built.view().Participants("demo"); !slices.Equal(got, []string{"h1", "h2"}) {
		t.Fatalf("participants = %v, want h1 and h2", got)
	}
}

func TestTheModeOfASessionIsAskUntilItIsSet(t *testing.T) {
	view := newRig(t, state.Session{Name: "alpha", Approvals: "strict"}, state.Session{Name: "beta"}).view()
	for name, want := range map[string]string{"alpha": "strict", "beta": "ask"} {
		if mode, found := view.Mode(name); !found || mode != want {
			t.Fatalf("mode of %s = %q, found %t, want %q", name, mode, found, want)
		}
	}
	if _, found := view.Mode("ghost"); found {
		t.Fatal("Mode found a session nobody recorded")
	}
}

func TestAConversationIsKnownByItsSessionOrItsTranscript(t *testing.T) {
	built := newRig(t, state.Session{Name: "quiet"})
	built.said(t, "closed", transcripts.Entry{Ts: "t1", Role: "user", Text: "salut"})
	view := built.view()
	if entries, known := view.Conversation("closed"); !known || len(entries) != 1 || entries[0].Text != "salut" {
		t.Fatalf("conversation of a transcript without session = %+v, known %t", entries, known)
	}
	if entries, known := view.Conversation("quiet"); !known || len(entries) != 0 {
		t.Fatalf("conversation of a quiet session = %+v, known %t, want an empty known one", entries, known)
	}
	if _, known := view.Conversation("ghost"); known {
		t.Fatal("a name without session nor transcript has a conversation")
	}
}

func TestLastEntriesKeepsTheEndInOrder(t *testing.T) {
	built := newRig(t)
	built.said(
		t, "alpha",
		transcripts.Entry{Ts: "t1", Role: "user", Text: "un"},
		transcripts.Entry{Ts: "t2", Role: "assistant", Text: "deux"},
		transcripts.Entry{Ts: "t3", Role: "user", Text: "trois"},
	)
	entries := built.view().LastEntries("alpha", 2)
	if len(entries) != 2 || entries[0].Text != "deux" || entries[1].Text != "trois" {
		t.Fatalf("last entries = %+v, want deux then trois", entries)
	}
}
