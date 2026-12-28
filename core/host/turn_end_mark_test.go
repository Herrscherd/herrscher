package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/session/record"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

type crashBeforeSettling struct{ record.Marks }

func (crashBeforeSettling) Settled(string) {}

func completeTurnThenCrash(t *testing.T, text string) (*hub, *state.State, string) {
	t.Helper()
	partDir := t.TempDir()
	h, st := newMarkHub(t, partDir, state.Session{Person: authz.LocalPersonID, Name: "main"})
	sink := h.records.liveSink(state.Session{Person: authz.LocalPersonID, Name: "main"})
	sink.Marks = crashBeforeSettling{sink.Marks}
	agent := newStandInAgent()
	d := testDriver(driverNeeds{
		name: "main",
		link: agent.link(),
		gate: noBudgetGate{},
		sink: sink,
	})
	agent.answers(t, d, inputFrame("question"), contracts.Event{T: eventwire.EventReply, Text: text, Done: true})
	return h, st, partDir
}

func TestCompletedTurnWithReplyAnnouncesNothingAfterACrashBeforeSettling(t *testing.T) {
	h, st, partDir := completeTurnThenCrash(t, "fini")
	sess, _ := st.FindSession("main")
	h.records.trail.Announce(sess.Name, sessionstore.MarksOf(sess))

	entries := transcripts.Read(discardLogger(), transcripts.Path(partDir, "main"), 10)
	if len(entries) != 2 || entries[1].Role != "assistant" || entries[1].Text != "fini" {
		t.Fatalf("transcript = %+v, want the question then the reply", entries)
	}
	if got, _ := st.FindSession("main"); got.InterruptedTurn != "" {
		t.Fatalf("mark = %q after the start, want cleared", got.InterruptedTurn)
	}
}

func TestCompletedTurnWithoutOutputAnnouncesNothingAfterACrashBeforeSettling(t *testing.T) {
	h, st, partDir := completeTurnThenCrash(t, "")
	sess, _ := st.FindSession("main")
	h.records.trail.Announce(sess.Name, sessionstore.MarksOf(sess))

	if entries := transcripts.Read(discardLogger(), transcripts.Path(partDir, "main"), 10); len(entries) != 1 || entries[0].Role != "user" {
		t.Fatalf("transcript = %+v, want the question and no notice for a completed turn", entries)
	}
	if got, _ := st.FindSession("main"); got.InterruptedTurn != "" {
		t.Fatalf("mark = %q after the start, want cleared", got.InterruptedTurn)
	}
}
