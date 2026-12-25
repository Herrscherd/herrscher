package host

import (
	"context"
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

var errTraceRefused = errors.New("transcript write refused")

func abandonDriver(h *hub, toBridge, from chan contracts.Event) *sessionDriver {
	return testDriver(abandonNeeds(h, toBridge, from))
}

func abandonNeeds(h *hub, toBridge, from chan contracts.Event) driverNeeds {
	return driverNeeds{
		name: "main",
		link: bridgelink.New(toBridge, from),
		sink: sessionSink{
			Transcript: func(e state.TranscriptEntry) error { return h.appendTranscript("main", e) },
			Marks:      liveMarks{hub: h, session: state.Session{Person: authz.LocalPersonID, Name: "main"}},
		},
	}
}

func startTurn(t *testing.T, d *sessionDriver) (contracts.Event, tokenGuard) {
	t.Helper()
	mustStartLink(t.Context(), t, d)
	event, guard, ok := d.prepareTurn(context.Background(), backlog.Item{Event: contracts.Event{T: eventwire.EventInput, Text: "question"}})
	if !ok {
		t.Fatal("prepareTurn refused the turn")
	}
	return event, guard
}

func refusingNotices(needs driverNeeds) driverNeeds {
	transcript := needs.sink.Transcript
	needs.sink.Transcript = func(e state.TranscriptEntry) error {
		if e.Kind == turnInterruptedKind {
			return errTraceRefused
		}
		return transcript(e)
	}
	return needs
}

func TestTurnAbandonedWhileAwaitingWritesItsNoticeBeforeSettling(t *testing.T) {
	partDir := t.TempDir()
	h, st := newMarkHub(t, partDir, state.Session{Person: authz.LocalPersonID, Name: "main"})
	from := make(chan contracts.Event)
	close(from)
	d := abandonDriver(h, make(chan contracts.Event, 8), from)
	event, guard := startTurn(t, d)
	d.runTurn(context.Background(), event, guard)

	entries := state.ReadTranscript(discardLogger(), state.TranscriptPath(partDir, "main"), 10)
	if len(entries) != 2 || entries[0].Role != "user" || entries[1].Kind != turnInterruptedKind || entries[1].TurnID != event.TurnID {
		t.Fatalf("transcript = %+v, want the question then the interruption of its turn", entries)
	}
	if got, _ := st.FindSession("main"); got.InterruptedTurn != "" {
		t.Fatalf("mark = %q, want cleared once the notice is written", got.InterruptedTurn)
	}
}

func TestTurnAbandonedKeepsItsMarkWhenTheNoticeIsRefused(t *testing.T) {
	partDir := t.TempDir()
	h, st := newMarkHub(t, partDir, state.Session{Person: authz.LocalPersonID, Name: "main"})
	from := make(chan contracts.Event)
	close(from)
	d := testDriver(refusingNotices(abandonNeeds(h, make(chan contracts.Event, 8), from)))
	event, guard := startTurn(t, d)
	d.runTurn(context.Background(), event, guard)

	entries := state.ReadTranscript(discardLogger(), state.TranscriptPath(partDir, "main"), 10)
	if len(entries) != 1 || entries[0].Role != "user" {
		t.Fatalf("transcript = %+v, want the question alone when the notice is refused", entries)
	}
	if got, _ := st.FindSession("main"); got.InterruptedTurn != event.TurnID {
		t.Fatalf("mark = %q, want %q kept for the next start", got.InterruptedTurn, event.TurnID)
	}
}

func TestTurnAbandonedWhenTheBridgeCannotBeReachedWritesItsNotice(t *testing.T) {
	partDir := t.TempDir()
	h, st := newMarkHub(t, partDir, state.Session{Person: authz.LocalPersonID, Name: "main"})
	needs := abandonNeeds(h, make(chan contracts.Event), make(chan contracts.Event))
	needs.language = func() i18n.Language {
		needs.link.HangUp()
		return i18n.English
	}
	d := testDriver(needs)
	event, guard := startTurn(t, d)
	d.runTurn(context.Background(), event, guard)

	entries := state.ReadTranscript(discardLogger(), state.TranscriptPath(partDir, "main"), 10)
	if len(entries) != 2 || entries[1].Kind != turnInterruptedKind {
		t.Fatalf("transcript = %+v, want the question then the interruption", entries)
	}
	if got, _ := st.FindSession("main"); got.InterruptedTurn != "" {
		t.Fatalf("mark = %q, want cleared", got.InterruptedTurn)
	}
}

func TestTurnAbandonedByHostStopLeavesItsMarkForTheNextStart(t *testing.T) {
	partDir := t.TempDir()
	h, st := newMarkHub(t, partDir, state.Session{Person: authz.LocalPersonID, Name: "main"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	d := abandonDriver(h, make(chan contracts.Event), make(chan contracts.Event))
	event, guard, ok := d.prepareTurn(ctx, backlog.Item{Event: contracts.Event{T: eventwire.EventInput, Text: "question"}})
	if !ok {
		t.Fatal("prepareTurn refused the turn")
	}
	d.runTurn(ctx, event, guard)

	if entries := state.ReadTranscript(discardLogger(), state.TranscriptPath(partDir, "main"), 10); len(entries) != 1 {
		t.Fatalf("transcript = %+v, want the question alone while the host stops", entries)
	}
	sess, _ := st.FindSession("main")
	if sess.InterruptedTurn != event.TurnID {
		t.Fatalf("mark = %q, want %q kept for the next start", sess.InterruptedTurn, event.TurnID)
	}
	h.announceInterruptedTurn(sess)
	if entries := state.ReadTranscript(discardLogger(), state.TranscriptPath(partDir, "main"), 10); len(entries) != 2 || entries[1].Kind != turnInterruptedKind {
		t.Fatalf("transcript = %+v, want the notice written at the next start", entries)
	}
}
