package control

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func sameEncoding(t *testing.T, got, want any) bool {
	t.Helper()
	gotJSON, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	wantJSON, err := json.Marshal(want)
	if err != nil {
		t.Fatal(err)
	}
	return bytes.Equal(gotJSON, wantJSON)
}

func TestAnEventTheBridgeWritesDecodesToTheSameBodyOnTheHost(t *testing.T) {
	sent := contracts.Event{Body: contracts.TurnFilesEvent{
		Dir:     "/outbox/s1/turn-1",
		Files:   []contracts.OutboundFile{{Path: "/outbox/s1/turn-1/a.png", Name: "a.png", ContentType: "image/png"}},
		Refused: []string{"big.bin"},
	}}
	var wire bytes.Buffer
	if err := WriteEvent(&wire, sent); err != nil {
		t.Fatalf("WriteEvent: %v", err)
	}
	var got []contracts.Event
	if err := ScanEvents(strings.NewReader(wire.String()), func(event contracts.Event) error {
		got = append(got, event)
		return nil
	}); err != nil {
		t.Fatalf("ScanEvents: %v", err)
	}
	if len(got) != 1 || !sameEncoding(t, got[0].Body, sent.Body) {
		t.Fatalf("host decoded %+v, want the body the bridge wrote: %+v", got, sent.Body)
	}
}
