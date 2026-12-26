package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func transcriptOnly(partDir string) sessionSink {
	return sessionSink{Transcript: func(e transcripts.Entry) error {
		return transcripts.Append(discardLogger(), transcripts.Path(partDir, "main"), e)
	}}
}

func finishTurn(t *testing.T, sink sessionSink, text string, outcome contracts.TurnOutcome) {
	t.Helper()
	agent := newStandInAgent()
	d := testDriver(driverNeeds{name: "main", link: agent.link(), gate: noBudgetGate{}, sink: sink})
	question := inputFrame("question")
	question.Event.TurnID = "turn-1"
	agent.answers(t, d, question, contracts.Event{T: eventwire.EventReply, Text: text, Done: true, Outcome: outcome})
}

func TestInterruptedTurnWithoutOutputRecordsTheInterruption(t *testing.T) {
	partDir := t.TempDir()
	finishTurn(t, transcriptOnly(partDir), "", contracts.TurnInterrupted)

	entries := transcripts.Read(discardLogger(), transcripts.Path(partDir, "main"), 10)
	if len(entries) != 2 || entries[1].Kind != transcripts.KindTurnInterrupted || entries[1].Role != "notice" || entries[1].TurnID != "turn-1" {
		t.Fatalf("transcript = %+v, want the question then a turn_interrupted notice for turn-1", entries)
	}
}

func TestInterruptedTurnWithoutOutputShowsTheNoticeInHistory(t *testing.T) {
	partDir := t.TempDir()
	finishTurn(t, transcriptOnly(partDir), "", contracts.TurnInterrupted)

	h := testHub(t, &hub{messages: clitext.NewMessages(), partDir: partDir, infos: testInfos(nil, partDir)})
	lines := h.Scrollback("main")
	if len(lines) != 2 || lines[1].Notice == nil || lines[1].Notice.Code != contracts.CodeTurnInterrupted {
		t.Fatalf("scrollback = %+v, want the question then the interruption notice", lines)
	}
}

func TestInterruptedTurnWithPartialOutputKeepsItAndRecordsTheInterruption(t *testing.T) {
	partDir := t.TempDir()
	finishTurn(t, transcriptOnly(partDir), "half a thought", contracts.TurnInterrupted)

	entries := transcripts.Read(discardLogger(), transcripts.Path(partDir, "main"), 10)
	if len(entries) != 3 || entries[1].Role != "assistant" || entries[1].Text != "half a thought" || entries[2].Kind != transcripts.KindTurnInterrupted {
		t.Fatalf("transcript = %+v, want the question, the partial reply then the interruption", entries)
	}
	h := testHub(t, &hub{messages: clitext.NewMessages(), partDir: partDir, infos: testInfos(nil, partDir)})
	lines := h.Scrollback("main")
	if len(lines) != 3 || lines[1].Text != "half a thought" || lines[2].Notice == nil {
		t.Fatalf("scrollback = %+v, want the question, the partial reply then the interruption notice", lines)
	}
}

func TestCompletedTurnRecordsNoInterruption(t *testing.T) {
	partDir := t.TempDir()
	finishTurn(t, transcriptOnly(partDir), "fini", contracts.TurnOutcome(""))

	for _, entry := range transcripts.Read(discardLogger(), transcripts.Path(partDir, "main"), 10) {
		if entry.Kind == transcripts.KindTurnInterrupted {
			t.Fatalf("transcript = %+v, a completed turn must not record an interruption", entry)
		}
	}
}
