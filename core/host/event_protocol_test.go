package host

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"net"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

func TestDaemonEventsDecodeTheVersionTheDaemonWrites(t *testing.T) {
	daemon, client := net.Pipe()
	defer obs.CloseRead(client)
	events := testEventSocket()
	defer events.Close()
	events.Attach(daemon, func() {})
	events.Publish("s1", contracts.Event{T: eventwire.EventChunk, Text: "hi"})
	line, err := bufio.NewReader(client).ReadBytes('\n')
	if err != nil {
		t.Fatal(err)
	}
	event, err := decodeDaemonEvent(bytes.TrimSpace(line))
	if err != nil {
		t.Fatalf("decode a frame of this version: %v", err)
	}
	if event.Session != "s1" || event.T != eventwire.EventChunk || event.Text != "hi" {
		t.Fatalf("decoded %+v", event)
	}
}

func TestDaemonEventsRefuseAnotherProtocolVersion(t *testing.T) {
	cases := map[string]string{
		"newer version": fmt.Sprintf(`{"protocol":%d,"session":"s1","t":"chunk"}`, protocol.Version+1),
		"no version":    `{"session":"s1","t":"chunk"}`,
		"version zero":  `{"protocol":0,"session":"s1","t":"chunk"}`,
	}
	for name, line := range cases {
		_, err := decodeDaemonEvent([]byte(line))
		if !errors.Is(err, errEventProtocolMismatch) {
			t.Errorf("%s: err = %v, want errEventProtocolMismatch", name, err)
		}
	}
}
