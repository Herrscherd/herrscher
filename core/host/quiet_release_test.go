package host

import (
	"context"
	"io"
	"slices"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func TestQuietWindowPassesCompactionStateAndReleasesItsTextAtTheEnd(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	var release func()
	gate := quietGateOf(storeWithWindow(t, windowAroundNoon()), quietNoon, func(_ time.Duration, fire func()) { release = fire })
	driver := newSessionDriver(clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: gateway}}, nil, nil, io.Discard)
	driver.deliverThrough(gate)

	const note = "plugin note held by the window"
	driver.fanOutHost(context.Background(), driver.compactionDone(contracts.TriggerManual, nil, note, 3))

	if len(gateway.events) != 1 || gateway.events[0].T != eventwire.EventCompactionDone || gateway.events[0].Text != "" {
		t.Fatalf("during the quiet window the gateway got %+v, want the compaction state without its text", gateway.events)
	}
	if release == nil {
		t.Fatal("no release armed for the text held by the quiet window")
	}
	release()
	select {
	case relay := <-driver.delivery.Relays():
		driver.delivery.Show(context.Background(), relay, false)
	case <-time.After(5 * time.Second):
		t.Fatal("the held text was not released at the end of the quiet window")
	}
	if len(gateway.events) != 2 || gateway.events[1].Text != note {
		t.Fatalf("after the window the gateway got %+v, want the held text", gateway.events)
	}
}

func TestASessionThatEndsInTheQuietWindowSaysWhatItNeverShowed(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	_, driver := quietDriver(t, windowAroundNoon(), gateway)
	driver.fanOutNotice(t.Context(), accountNotice())
	ended, end := context.WithCancel(t.Context())
	end()

	driver.run(ended)

	if !slices.ContainsFunc(gateway.events, func(event contracts.Event) bool {
		return event.Notice != nil && event.Notice.Code == contracts.CodeHeldNoticesLost
	}) {
		t.Fatalf("the ended session sent %+v, want the count of what the quiet window held", gateway.events)
	}
}
