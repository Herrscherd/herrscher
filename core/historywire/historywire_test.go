package historywire

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestAHistoryLargerThanAWireLineCrossesTheWire(t *testing.T) {
	result := strings.Repeat("<é\n\x01", 400_000)
	want := contracts.History{Messages: []contracts.HistoryMessage{{Role: contracts.RoleAssistant, Calls: []contracts.HistoryCall{{ID: "c1", Tool: "Read", Result: result}}}}}
	events, err := History("9", want)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	var collector Collector
	complete := false
	for _, event := range events {
		data, marshalErr := json.Marshal(contracts.Event{Body: event})
		if marshalErr != nil {
			t.Fatalf("Marshal: %v", marshalErr)
		}
		decoded, decodeErr := contracts.DecodeEvent(bytes.TrimSpace(data))
		if decodeErr != nil {
			t.Fatalf("DecodeEvent: %v", decodeErr)
		}
		body, ok := decoded.Body.(contracts.HistoryEvent)
		if !ok || body.CallID != "9" {
			t.Fatalf("frame = %+v, want a history frame for call 9", decoded.Body)
		}
		if complete, err = collector.Add(body); err != nil {
			t.Fatalf("Add: %v", err)
		}
	}
	got, err := collector.History()
	if err != nil || !complete {
		t.Fatalf("History = %v, complete = %v", err, complete)
	}
	if !slices.EqualFunc(got.Messages, want.Messages, sameMessage) {
		t.Fatal("the history changed across the wire")
	}
}

func TestChunksNeverCutARune(t *testing.T) {
	text := strings.Repeat("a", ChunkLimit-1) + "é" + strings.Repeat("b", 10)
	end := chunkEnd(text)
	if end != ChunkLimit-1 {
		t.Fatalf("chunkEnd = %d, want %d, before the rune that straddles the limit", end, ChunkLimit-1)
	}
}

func TestHistoryRoundTrips(t *testing.T) {
	want := contracts.History{Messages: []contracts.HistoryMessage{
		{Role: contracts.RoleUser, Text: "lis le fichier"},
		{Role: contracts.RoleAssistant, Text: "voilà", Calls: []contracts.HistoryCall{
			{ID: "c1", Tool: "Read", Input: `{"path":"a.go"}`, Result: "package a", ResultIsError: true},
		}},
	}}
	events, err := History("1", want)
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	if len(events) != 1 || !events[0].Done {
		t.Fatalf("events = %+v, want one final history frame", events)
	}
	got, err := DecodeHistory(events)
	if err != nil {
		t.Fatalf("DecodeHistory: %v", err)
	}
	if !slices.EqualFunc(got.Messages, want.Messages, sameMessage) {
		t.Fatalf("history = %+v, want %+v", got, want)
	}
}

func sameMessage(a, b contracts.HistoryMessage) bool {
	return a.Role == b.Role && a.Text == b.Text && slices.Equal(a.Calls, b.Calls)
}

func TestPruneAndOutcomeRoundTrip(t *testing.T) {
	edits := []contracts.HistoryEdit{{CallID: "c1", Action: contracts.PruneResult, KeepChars: 40}, {CallID: "c2", Action: contracts.PruneCall}}
	event, err := Prune("7", edits)
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	gotEdits, err := DecodePrune(event)
	if err != nil {
		t.Fatalf("DecodePrune: %v", err)
	}
	if !slices.Equal(gotEdits, edits) {
		t.Fatalf("edits = %+v, want %+v", gotEdits, edits)
	}
	outcome := contracts.PruneOutcome{Edited: 2, CharsBefore: 900, CharsAfter: 120}
	pruned, err := Pruned("7", outcome)
	if err != nil {
		t.Fatalf("Pruned: %v", err)
	}
	gotOutcome, err := DecodePruned(pruned)
	if err != nil {
		t.Fatalf("DecodePruned: %v", err)
	}
	if gotOutcome != outcome {
		t.Fatalf("outcome = %+v, want %+v", gotOutcome, outcome)
	}
}

func TestPruneCarriesKeepTailBothWays(t *testing.T) {
	edits := []contracts.HistoryEdit{{CallID: "c3", Action: contracts.PruneResult, KeepChars: 10, KeepTail: 25}}
	event, err := Prune("9", edits)
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if !strings.Contains(event.Text, `"keep_tail":25`) {
		t.Fatalf("wire = %s, want the keep_tail of the edit on it", event.Text)
	}
	gotEdits, err := DecodePrune(event)
	if err != nil {
		t.Fatalf("DecodePrune: %v", err)
	}
	if !slices.Equal(gotEdits, edits) {
		t.Fatalf("edits = %+v, want %+v", gotEdits, edits)
	}
}

func TestUnknownActionDoesNotDecode(t *testing.T) {
	_, err := DecodePrune(contracts.HistoryPruneEvent{Text: `[{"call_id":"c1","action":"explode"}]`})
	if !errors.Is(err, ErrFrameMalformed) || !errors.Is(err, contracts.ErrUnknownPruneAction) {
		t.Fatalf("DecodePrune = %v, want a malformed frame naming the unknown action", err)
	}
}

func TestChunksAreValidUTF8(t *testing.T) {
	events, err := History("1", contracts.History{Messages: []contracts.HistoryMessage{{Role: contracts.RoleUser, Text: strings.Repeat("é", ChunkLimit)}}})
	if err != nil {
		t.Fatalf("History: %v", err)
	}
	for i, event := range events {
		if !utf8.ValidString(event.Text) {
			t.Fatalf("frame %d of %d is not valid UTF-8", i, len(events))
		}
	}
}

func TestHistoryPastTheLimitIsRefusedByItsSender(t *testing.T) {
	_, err := History("1", contracts.History{Messages: []contracts.HistoryMessage{{Role: contracts.RoleUser, Text: strings.Repeat("a", HistoryLimit)}}})
	if !errors.Is(err, ErrHistoryTooLarge) {
		t.Fatalf("History = %v, want ErrHistoryTooLarge", err)
	}
	if !errors.Is(DecodeFailure(Failure("1", err)), ErrHistoryTooLarge) {
		t.Fatal("the refusal loses ErrHistoryTooLarge across the wire")
	}
}

func TestCollectorRefusesAHistoryPastTheLimit(t *testing.T) {
	var collector Collector
	piece := contracts.HistoryEvent{Text: strings.Repeat("a", ChunkLimit)}
	for range HistoryLimit / ChunkLimit {
		if _, err := collector.Add(piece); err != nil {
			t.Fatalf("Add under the limit: %v", err)
		}
	}
	if _, err := collector.Add(piece); !errors.Is(err, ErrHistoryTooLarge) {
		t.Fatalf("Add past the limit = %v, want ErrHistoryTooLarge", err)
	}
}

func TestFailuresKeepTheirCauseAcrossTheWire(t *testing.T) {
	for _, cause := range []error{ErrNoHistoryEditor, contracts.ErrInvalidHistoryEdit, contracts.ErrUnknownHistoryCall} {
		sent := fmt.Errorf("bridge: %w", cause)
		got := DecodeFailure(Failure("1", sent))
		if !errors.Is(got, cause) {
			t.Fatalf("DecodeFailure(Failure(%v)) = %v, want it to match %v", sent, got, cause)
		}
		if got.Error() != sent.Error() {
			t.Fatalf("text = %q, want %q", got.Error(), sent.Error())
		}
	}
	if !errors.Is(DecodeFailure(NoPort("1")), ErrNoHistoryEditor) {
		t.Fatal("a no-port frame does not decode to ErrNoHistoryEditor")
	}
	plain := DecodeFailure(Failure("1", errors.New("disque plein")))
	if errors.Is(plain, ErrNoHistoryEditor) || errors.Is(plain, contracts.ErrInvalidHistoryEdit) || errors.Is(plain, contracts.ErrUnknownHistoryCall) {
		t.Fatalf("an untyped failure %v matches a typed cause", plain)
	}
}

func TestPruneRefusesMoreEditsThanOneFrameCarries(t *testing.T) {
	edits := make([]contracts.HistoryEdit, MaxPruneEdits+1)
	for i := range edits {
		edits[i] = contracts.HistoryEdit{CallID: strconv.Itoa(i), Action: contracts.PruneCall}
	}
	if _, err := Prune("1", edits); !errors.Is(err, ErrTooManyEdits) {
		t.Fatalf("Prune of %d edits = %v, want ErrTooManyEdits", len(edits), err)
	}
	if _, err := Prune("1", edits[:MaxPruneEdits]); err != nil {
		t.Fatalf("Prune of %d edits = %v, want the largest frame accepted", MaxPruneEdits, err)
	}
}

func TestPruneRefusesEditsPastAFrame(t *testing.T) {
	_, err := Prune("1", []contracts.HistoryEdit{{CallID: strings.Repeat("c", ChunkLimit), Action: contracts.PruneCall}})
	if !errors.Is(err, ErrHistoryTooLarge) {
		t.Fatalf("Prune = %v, want ErrHistoryTooLarge", err)
	}
}
