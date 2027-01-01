package host

import (
	"errors"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

var errTraceRefused = errors.New("transcript write refused")

func abandonNeeds(h *hub, agent standInAgent) driverNeeds {
	return driverNeeds{
		name: "main",
		link: agent.link(),
		sink: sessionSink{
			Transcript: func(e transcripts.Entry) error { return h.records.trail.Write("main", e) },
			Marks:      liveMarks{records: h.records, session: state.Session{Person: authz.LocalPersonID, Name: "main"}},
		},
	}
}

func refusingNotices(needs driverNeeds) driverNeeds {
	transcript := needs.sink.Transcript
	needs.sink.Transcript = func(e transcripts.Entry) error {
		if e.Kind == transcripts.KindTurnInterrupted {
			return errTraceRefused
		}
		return transcript(e)
	}
	return needs
}

func TestTurnAbandonedWhileAwaitingWritesItsNoticeBeforeSettling(t *testing.T) {
	partDir := t.TempDir()
	h, st := newMarkHub(t, partDir, state.Session{Person: authz.LocalPersonID, Name: "main"})
	agent := newStandInAgent()
	event := agent.hangsUp(t, testDriver(abandonNeeds(h, agent)), inputFrame("question"))

	entries := transcripts.Read(discardLogger(), transcripts.Path(partDir, "main"), 10)
	if len(entries) != 2 || entries[0].Role != "user" || entries[1].Kind != transcripts.KindTurnInterrupted || entries[1].TurnID != event.TurnID {
		t.Fatalf("transcript = %+v, want the question then the interruption of its turn", entries)
	}
	if got, _ := st.FindSession("main"); got.InterruptedTurn != "" {
		t.Fatalf("mark = %q, want cleared once the notice is written", got.InterruptedTurn)
	}
}

func TestTurnAbandonedKeepsItsMarkWhenTheNoticeIsRefused(t *testing.T) {
	partDir := t.TempDir()
	h, st := newMarkHub(t, partDir, state.Session{Person: authz.LocalPersonID, Name: "main"})
	agent := newStandInAgent()
	event := agent.hangsUp(t, testDriver(refusingNotices(abandonNeeds(h, agent))), inputFrame("question"))

	entries := transcripts.Read(discardLogger(), transcripts.Path(partDir, "main"), 10)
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
	tap := &socketTap{}
	needs := abandonNeeds(h, standInAgent{heard: make(chan contracts.Event), says: make(chan contracts.Event)})
	needs.publish = tap.record
	needs.language = func() i18n.Language {
		needs.link.HangUp()
		return i18n.English
	}
	d := testDriver(needs)
	stop := startDriver(t.Context(), t, d)
	mustPush(t, d.Backlog, inputFrame("question"))
	awaitSignal(t, pollEvery(t, time.Millisecond), "the turn is abandoned", func() bool { return len(abandonedTexts(tap.snapshot())) == 1 })
	stop()

	entries := transcripts.Read(discardLogger(), transcripts.Path(partDir, "main"), 10)
	if len(entries) != 2 || entries[1].Kind != transcripts.KindTurnInterrupted {
		t.Fatalf("transcript = %+v, want the question then the interruption", entries)
	}
	if got, _ := st.FindSession("main"); got.InterruptedTurn != "" {
		t.Fatalf("mark = %q, want cleared", got.InterruptedTurn)
	}
}

func TestTurnAbandonedByHostStopLeavesItsMarkForTheNextStart(t *testing.T) {
	partDir := t.TempDir()
	h, st := newMarkHub(t, partDir, state.Session{Person: authz.LocalPersonID, Name: "main"})
	agent := newStandInAgent()
	event := agent.isLeftWithoutAnswer(t, testDriver(abandonNeeds(h, agent)), inputFrame("question"))

	if entries := transcripts.Read(discardLogger(), transcripts.Path(partDir, "main"), 10); len(entries) != 1 {
		t.Fatalf("transcript = %+v, want the question alone while the host stops", entries)
	}
	sess, _ := st.FindSession("main")
	if sess.InterruptedTurn != event.TurnID {
		t.Fatalf("mark = %q, want %q kept for the next start", sess.InterruptedTurn, event.TurnID)
	}
	h.records.trail.Announce(sess.Name, sessionstore.MarksOf(sess))
	if entries := transcripts.Read(discardLogger(), transcripts.Path(partDir, "main"), 10); len(entries) != 2 || entries[1].Kind != transcripts.KindTurnInterrupted {
		t.Fatalf("transcript = %+v, want the notice written at the next start", entries)
	}
}
