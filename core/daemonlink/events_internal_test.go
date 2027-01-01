package daemonlink

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"net"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"
	"github.com/Herrscherd/herrscher/core/internal/eventjournal"
	"github.com/Herrscherd/herrscher/core/internal/eventsocket"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

func TestDecodeEventReadsSessionAndSeqApartFromTheEvent(t *testing.T) {
	event, err := decodeEvent(fmt.Appendf(nil, `{"protocol":%d,"session":"api","seq":7,"t":"chunk","text":"hi"}`, protocol.Version))
	if err != nil {
		t.Fatalf("decodeEvent: %v", err)
	}
	if event.Session != "api" || event.Seq != 7 || textOf(event) != "hi" {
		t.Fatalf("event = %+v, want session api, seq 7, text hi", event)
	}
}

func TestDecodeEventRefusesAWrongJSONTypeOfAnEventField(t *testing.T) {
	_, err := decodeEvent(fmt.Appendf(nil, `{"protocol":%d,"session":"api","seq":7,"t":"chunk","tokens":"12"}`, protocol.Version))
	if !errors.Is(err, contracts.ErrInvalidEvent) {
		t.Fatalf("err = %v, want contracts.ErrInvalidEvent", err)
	}
}

func TestDecodeEventReadsTheFramesTheDaemonWrites(t *testing.T) {
	daemon, client := net.Pipe()
	defer obs.CloseRead(client)
	events := eventsocket.New(eventjournal.New(time.Now()), time.Now)
	defer events.Close()
	events.Attach(daemon, func() {})
	events.Publish("s1", contracts.Event{Body: contracts.ChunkEvent{Text: "hi"}})
	line, err := bufio.NewReader(client).ReadBytes('\n')
	if err != nil {
		t.Fatal(err)
	}
	event, err := decodeEvent(bytes.TrimSpace(line))
	if err != nil {
		t.Fatalf("decode a frame of this version: %v", err)
	}
	if event.Session != "s1" || event.Body.Type() != contracts.EventChunk || textOf(event) != "hi" {
		t.Fatalf("decoded %+v", event)
	}
}

func TestDecodeEventRefusesAnotherProtocolVersion(t *testing.T) {
	for name, line := range map[string]string{
		"newer version": fmt.Sprintf(`{"protocol":%d,"session":"s1","t":"chunk"}`, protocol.Version+1),
		"no version":    `{"session":"s1","t":"chunk"}`,
		"version zero":  `{"protocol":0,"session":"s1","t":"chunk"}`,
	} {
		if _, err := decodeEvent([]byte(line)); !errors.Is(err, errEventProtocolMismatch) {
			t.Errorf("%s: err = %v, want errEventProtocolMismatch", name, err)
		}
	}
}

func textOf(event Event) string {
	chunk := eventview.BodyAs[contracts.ChunkEvent](event.Body)
	return chunk.Text
}
