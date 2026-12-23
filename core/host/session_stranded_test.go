package host

import (
	"bytes"
	"context"
	"log/slog"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func strandTwoTexts(driver *sessionDriver) {
	released := &eventRecordingGateway{kindedGateway: kindedGateway{kind: "departed"}}
	driver.released = map[string]bool{"departed": true}
	for range 2 {
		driver.emitToGateway(context.Background(), 0, contracts.GatewaySet{Gateway: released}, contracts.Event{Text: "held"})
	}
}

func TestStrandedLossesAreReportedOnceWhenAGatewayIsBoundAgain(t *testing.T) {
	driver := newReleasedDropDriver()
	strandTwoTexts(driver)
	chat := &eventRecordingGateway{kindedGateway: kindedGateway{kind: "chat"}}
	driver.bind([]contracts.GatewaySet{{Gateway: chat}}, nil, nil)
	if len(driver.held.undeliveredSignal) != 1 {
		t.Fatal("rebinding a gateway did not signal the stranded losses")
	}
	driver.flushUndelivered(context.Background())
	if got := undeliveredCountsIn(chat.events); len(got) != 1 || got[0] != 2 {
		t.Fatalf("undelivered reports = %v, want exactly one report of 2", got)
	}
	<-driver.held.undeliveredSignal
	driver.bind([]contracts.GatewaySet{{Gateway: chat}}, nil, nil)
	if len(driver.held.undeliveredSignal) != 0 {
		t.Fatal("a second rebinding signalled losses that were already reported")
	}
	driver.flushUndelivered(context.Background())
	if got := undeliveredCountsIn(chat.events); len(got) != 1 {
		t.Fatalf("a second rebinding sent reports %v, want no new one", got)
	}
}

func TestStoppingWithStrandedLossesLogsTheirCount(t *testing.T) {
	driver := newReleasedDropDriver()
	strandTwoTexts(driver)
	var logs bytes.Buffer
	driver.noticeLog = slog.New(slog.NewTextHandler(&logs, nil))
	driver.stopHeld(context.Background())
	if !bytes.Contains(logs.Bytes(), []byte("count=2")) {
		t.Fatalf("stopping logged %q, want the 2 stranded texts", logs.String())
	}
}
