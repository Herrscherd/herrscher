package control

import (
	"bytes"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/eventwire"
)

func TestWriteThenScanRoundTrip(t *testing.T) {
	want := []contracts.Event{
		{
			T: eventwire.EventHuman, Who: "alice", Text: "refactor the env loader",
			SessionIncarnation: "incarnation-a", TurnID: "turn-a", Agent: "reviewer",
		},
		{T: eventwire.EventStatus, Text: "reading envfile.go"},
		{T: eventwire.EventChunk, Text: "proposing 3 changes"},
		{T: eventwire.EventReply, Text: "done", Done: true},
		{T: eventwire.EventPick, Value: "2"},
	}
	var buf bytes.Buffer
	for _, e := range want {
		if err := WriteEvent(&buf, e); err != nil {
			t.Fatalf("WriteEvent(%v): %v", e, err)
		}
	}
	var got []contracts.Event
	if err := ScanEvents(&buf, func(e contracts.Event) error { got = append(got, e); return nil }); err != nil {
		t.Fatalf("ScanEvents: %v", err)
	}
	if len(got) != len(want) {
		t.Fatalf("got %d events, want %d (%v)", len(got), len(want), got)
	}
	for i := range want {
		if !sameEvent(got[i], want[i]) {
			t.Errorf("event %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func TestWriteEventOneLinePerEvent(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteEvent(&buf, contracts.Event{T: eventwire.EventChunk, Text: "a\nb"}); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(buf.String(), "\n"); n != 1 {
		t.Fatalf("encoded form has %d newlines, want exactly 1 (text newline must be escaped)", n)
	}
}

func TestScanRejectsABareLine(t *testing.T) {
	r := strings.NewReader("2\n")
	called := false
	err := ScanEvents(r, func(contracts.Event) error { called = true; return nil })
	if !errors.Is(err, ErrMalformedEventLine) {
		t.Fatalf("ScanEvents of a bare line = %v, want ErrMalformedEventLine", err)
	}
	if called {
		t.Fatal("fn was called for a bare line, want it refused as a protocol error")
	}
}

func TestScanRejectsMalformedJSONLine(t *testing.T) {
	r := strings.NewReader(`{"t":"chunk","text":` + "\n")
	called := false
	err := ScanEvents(r, func(contracts.Event) error { called = true; return nil })
	if err == nil {
		t.Fatal("ScanEvents returned nil for a malformed JSON line, want an error")
	}
	if called {
		t.Fatal("fn was called for a malformed JSON line, want it skipped as a protocol error")
	}
}

func TestScanSkipsBlankLines(t *testing.T) {
	r := strings.NewReader("\n  \n{\"t\":\"pick\",\"value\":\"1\"}\n\n")
	count := 0
	if err := ScanEvents(r, func(contracts.Event) error { count++; return nil }); err != nil {
		t.Fatal(err)
	}
	if count != 1 {
		t.Fatalf("decoded %d events, want 1 (blank lines skipped)", count)
	}
}

func sameEvent(a, b contracts.Event) bool {
	aj, errA := json.Marshal(a)
	bj, errB := json.Marshal(b)
	return errA == nil && errB == nil && bytes.Equal(aj, bj)
}
