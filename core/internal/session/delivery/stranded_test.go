package delivery

import (
	"bytes"
	"context"
	"log/slog"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

func strandTwoTexts(driver *Delivery) {
	released := &eventRecordingGateway{namedGateway: namedGateway{kind: "departed"}}
	unfollow(driver, released)
	for range 2 {
		driver.Emit(context.Background(), roomAt(0, released), contracts.Event{Body: contracts.ChunkEvent{Text: "held"}})
	}
}

func TestStrandedLossesAreReportedOnceWhenAGatewayIsBoundAgain(t *testing.T) {
	driver := deliveryTo()
	strandTwoTexts(driver)
	chat := &eventRecordingGateway{namedGateway: namedGateway{kind: "chat"}}
	follow(driver, plugin.GatewaySet{Gateway: chat})
	if len(driver.undeliveredSignal) != 1 {
		t.Fatal("rebinding a gateway did not signal the stranded losses")
	}
	driver.flushUndelivered(context.Background())
	if got := undeliveredCountsIn(chat.events); len(got) != 1 || got[0] != 2 {
		t.Fatalf("undelivered reports = %v, want exactly one report of 2", got)
	}
	<-driver.undeliveredSignal
	follow(driver, plugin.GatewaySet{Gateway: chat})
	if len(driver.undeliveredSignal) != 0 {
		t.Fatal("a second rebinding signalled losses that were already reported")
	}
	driver.flushUndelivered(context.Background())
	if got := undeliveredCountsIn(chat.events); len(got) != 1 {
		t.Fatalf("a second rebinding sent reports %v, want no new one", got)
	}
}

func TestStoppingWithStrandedLossesLogsTheirCount(t *testing.T) {
	driver := deliveryTo()
	strandTwoTexts(driver)
	var logs bytes.Buffer
	driver.log = slog.New(slog.NewTextHandler(&logs, nil))
	driver.Stop(context.Background())
	if !bytes.Contains(logs.Bytes(), []byte("count=2")) {
		t.Fatalf("stopping logged %q, want the 2 stranded texts", logs.String())
	}
}
