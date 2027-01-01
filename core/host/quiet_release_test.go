package host

import (
	"context"
	"slices"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
)

func TestQuietWindowPassesCompactionStateAndReleasesItsTextAtTheEnd(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	var release func()
	gate := quietGateOf(storeWithWindow(t, windowAroundNoon()), quietNoon, func(_ time.Duration, fire func()) { release = fire })
	driver := testDriver(driverNeeds{name: "s1", following: followedBy(plugin.GatewaySet{Gateway: gateway}), quiet: gate})

	const note = "plugin note held by the window"
	driver.Voice.Say(context.Background(), compactionDoneEvent(3))
	driver.Voice.Say(context.Background(), contracts.Event{Body: contracts.StatusTextEvent{Text: note}})

	if len(gateway.events) != 1 || gateway.events[0].Body.Type() != contracts.EventCompactionDone || eventview.Of(gateway.events[0]).Text != "" {
		t.Fatalf("during the quiet window the gateway got %+v, want the compaction state without its text", gateway.events)
	}
	if release == nil {
		t.Fatal("no release armed for the text held by the quiet window")
	}
	release()
	for range 2 {
		select {
		case relay := <-driver.Delivery.Relays():
			driver.Delivery.Show(context.Background(), relay, false)
		case <-time.After(5 * time.Second):
			t.Fatal("the held text was not released at the end of the quiet window")
		}
	}
	if len(gateway.events) != 3 || eventview.Of(gateway.events[2]).Text != note {
		t.Fatalf("after the window the gateway got %+v, want the held text", gateway.events)
	}
}

func TestASessionThatEndsInTheQuietWindowSaysWhatItNeverShowed(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	_, driver := quietDriver(t, windowAroundNoon(), gateway)
	driver.Voice.ShowNotice(t.Context(), accountNotice())
	ended, end := context.WithCancel(t.Context())
	end()

	driver.Run(ended)

	if !slices.ContainsFunc(gateway.events, func(event contracts.Event) bool {
		return eventview.Of(event).Notice != nil && eventview.Of(event).Notice.Code == contracts.CodeHeldNoticesLost
	}) {
		t.Fatalf("the ended session sent %+v, want the count of what the quiet window held", gateway.events)
	}
}
