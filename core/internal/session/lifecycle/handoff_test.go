package lifecycle

import (
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func entries(n int) []transcripts.Entry {
	out := make([]transcripts.Entry, 0, n)
	for i := range n {
		role := "user"
		if i%2 == 1 {
			role = "assistant"
		}
		out = append(out, transcripts.Entry{Role: role, Text: "msg" + string(rune('A'+i))})
	}
	return out
}

func TestHandoffTextFullReplaysEverything(t *testing.T) {
	seed := handoffText(entries(3), contracts.HandoffFull)
	for _, want := range []string{"msgA", "msgB", "msgC"} {
		if !strings.Contains(seed, want) {
			t.Fatalf("full seed missing %q:\n%s", want, seed)
		}
	}
}

func TestHandoffTextSummaryKeepsTailAndNotesElision(t *testing.T) {
	seed := handoffText(entries(handoffSummaryTail+3), contracts.HandoffSummary)
	if strings.Contains(seed, "msgA") {
		t.Fatalf("summary must drop the oldest turn:\n%s", seed)
	}
	if !strings.Contains(seed, "3 earlier turns elided") {
		t.Fatalf("summary must note elided turns:\n%s", seed)
	}
}

func TestHandoffTextOfAnEmptyTranscriptIsEmpty(t *testing.T) {
	if handoffText(nil, contracts.HandoffFull) != "" {
		t.Fatal("no transcript must yield no message")
	}
}

func TestHandoffTextHasNoEmptyAssistantLine(t *testing.T) {
	seed := handoffText([]transcripts.Entry{
		{Role: "user", Text: "question"},
		{Role: "assistant", Text: "", Displayed: "SHOWN-ONLY-NOTICE"},
	}, contracts.HandoffFull)
	if strings.Contains(seed, "assistant:") || strings.Contains(seed, "SHOWN-ONLY-NOTICE") {
		t.Fatalf("handoff seed injects a reply without model text:\n%s", seed)
	}
	if !strings.Contains(seed, "user: question") {
		t.Fatalf("handoff seed lacks the user line:\n%s", seed)
	}
}

func TestHandoffTextReadsTextNotDisplayedText(t *testing.T) {
	seed := handoffText([]transcripts.Entry{
		{Role: "assistant", Text: "hello", Displayed: "hello\n\nSHOWN-ONLY-NOTICE"},
	}, contracts.HandoffFull)
	if strings.Contains(seed, "SHOWN-ONLY-NOTICE") {
		t.Fatalf("handoff seed carries the notice shown to the user, want the model text only:\n%s", seed)
	}
	if !strings.Contains(seed, "assistant: hello") {
		t.Fatalf("handoff seed lacks the model text:\n%s", seed)
	}
}
