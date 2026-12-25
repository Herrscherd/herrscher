package host

import (
	"context"
	"io"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func TestFanOutFiresEmitTap(t *testing.T) {
	var got []contracts.Event
	d := newSessionDriver(clitext.NewMessages(), "s", nil, nil, nil, io.Discard)
	d.emitTap = func(e contracts.Event) { got = append(got, e) }
	d.fanOut(context.Background(), contracts.Event{T: eventwire.EventThinking, Text: "hmm"})
	d.fanOut(context.Background(), contracts.Event{T: eventwire.EventReply, Text: "done", Done: true})
	if len(got) != 2 || got[0].T != eventwire.EventThinking || got[1].T != eventwire.EventReply || !got[1].Done {
		t.Fatalf("tap saw %+v", got)
	}
}
