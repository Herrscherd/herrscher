package host

import (
	"context"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/bridgelink"
	"github.com/Herrscherd/herrscher/core/internal/session/record"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/outbox"
)

type crashBeforeSettling struct{ record.Marks }

func (crashBeforeSettling) Settled(string) {}

func completeTurnThenCrash(t *testing.T, text string) (*hub, *state.State, string) {
	t.Helper()
	partDir := t.TempDir()
	h, st := newMarkHub(t, partDir, state.Session{Person: authz.LocalPersonID, Name: "main"})
	h.openTurnMark("main", "turn-1")
	sink := h.liveSink(state.Session{Person: authz.LocalPersonID, Name: "main"})
	sink.Marks = crashBeforeSettling{sink.Marks}
	d := testDriver(driverNeeds{
		name: "main",
		link: bridgelink.New(make(chan contracts.Event, 8), make(chan contracts.Event, 8)),
		gate: noBudgetGate{},
		sink: sink,
	})
	d.signature.Open("turn-1")
	d.recorded = d.book.Pick("turn-1")
	d.completeTurn(context.Background(), contracts.Event{T: eventwire.EventReply, Text: text, Done: true, TurnID: "turn-1"}, outbox.Frame{})
	return h, st, partDir
}

func TestCompletedTurnWithReplyAnnouncesNothingAfterACrashBeforeSettling(t *testing.T) {
	h, st, partDir := completeTurnThenCrash(t, "fini")
	sess, _ := st.FindSession("main")
	h.announceInterruptedTurn(sess)

	entries := state.ReadTranscript(discardLogger(), state.TranscriptPath(partDir, "main"), 10)
	if len(entries) != 1 || entries[0].Role != "assistant" || entries[0].Text != "fini" {
		t.Fatalf("transcript = %+v, want the reply alone", entries)
	}
	if got, _ := st.FindSession("main"); got.InterruptedTurn != "" {
		t.Fatalf("mark = %q after the start, want cleared", got.InterruptedTurn)
	}
}

func TestCompletedTurnWithoutOutputAnnouncesNothingAfterACrashBeforeSettling(t *testing.T) {
	h, st, partDir := completeTurnThenCrash(t, "")
	sess, _ := st.FindSession("main")
	h.announceInterruptedTurn(sess)

	if entries := state.ReadTranscript(discardLogger(), state.TranscriptPath(partDir, "main"), 10); len(entries) != 0 {
		t.Fatalf("transcript = %+v, want no notice for a completed turn", entries)
	}
	if got, _ := st.FindSession("main"); got.InterruptedTurn != "" {
		t.Fatalf("mark = %q after the start, want cleared", got.InterruptedTurn)
	}
}
