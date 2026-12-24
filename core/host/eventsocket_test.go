//go:build !windows

package host

import (
	"bufio"
	"context"
	"encoding/json"
	"io"
	"net"
	"testing"
	"testing/synctest"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
	"github.com/Herrscherd/herrscher/core/internal/obs"
)

func TestMarshalSessionEvent(t *testing.T) {
	line, err := marshalSessionEvent("sess-1", contracts.Event{
		T: eventwire.EventThinking, Who: "seed", Text: "je réfléchis", Value: "", Done: false, Cost: 0,
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := len(line); n == 0 || line[n-1] != '\n' {
		t.Fatalf("line must be newline-terminated: %q", line)
	}
	var got struct {
		Session string  `json:"session"`
		T       string  `json:"t"`
		Who     string  `json:"who"`
		Text    string  `json:"text"`
		Done    bool    `json:"done"`
		Cost    float64 `json:"cost"`
	}
	if err := json.Unmarshal(line, &got); err != nil {
		t.Fatal(err)
	}
	if got.Session != "sess-1" || got.T != eventwire.EventThinking || got.Who != "seed" || got.Text != "je réfléchis" {
		t.Fatalf("wire event = %+v", got)
	}
}

func TestEventSocketPublishReachesSubscriber(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		es := newEventSocket()
		defer es.closeAll()
		server, client := net.Pipe()
		defer obs.CloseRead(client)
		es.add(server)

		es.Publish("sess-1", contracts.Event{T: eventwire.EventChunk, Text: "hello"})

		line, err := bufio.NewReader(client).ReadString('\n')
		if err != nil {
			t.Fatalf("read: %v", err)
		}
		var got struct {
			Session string `json:"session"`
			T       string `json:"t"`
			Text    string `json:"text"`
		}
		if err := json.Unmarshal([]byte(line), &got); err != nil {
			t.Fatalf("unmarshal %q: %v", line, err)
		}
		if got.Session != "sess-1" || got.T != eventwire.EventChunk || got.Text != "hello" {
			t.Fatalf("received %+v", got)
		}
	})
}

func TestPublishNilSocketNoop(_ *testing.T) {
	var es *eventSocket
	es.Publish("s", contracts.Event{T: eventwire.EventChunk})
}

func TestFanOutFiresEmitTap(t *testing.T) {
	var got []contracts.Event
	d := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "s", nil, nil, nil, io.Discard)
	d.emitTap = func(e contracts.Event) { got = append(got, e) }
	d.fanOut(context.Background(), contracts.Event{T: eventwire.EventThinking, Text: "hmm"})
	d.fanOut(context.Background(), contracts.Event{T: eventwire.EventReply, Text: "done", Done: true})
	if len(got) != 2 || got[0].T != eventwire.EventThinking || got[1].T != eventwire.EventReply || !got[1].Done {
		t.Fatalf("tap saw %+v", got)
	}
}
