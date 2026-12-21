package host

import (
	"io"
	"slices"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func fillNoticeQueue(driver *sessionDriver) {
	for range cap(driver.notices) {
		driver.notices <- noticeDelivery{}
	}
}

func undeliveredCountsOf(gateway *emittingNoticeGateway) []int {
	var counts []int
	for index := range gateway.events {
		notice := gateway.events[index].Notice
		if notice == nil || notice.Code != contracts.CodeNoticesUndelivered {
			continue
		}
		for _, arg := range notice.Args {
			if count, ok := arg.Value().(int); ok && arg.Kind() == contracts.ArgCount {
				counts = append(counts, count)
			}
		}
	}
	return counts
}

func undeliveredDriver(gateway *emittingNoticeGateway) *sessionDriver {
	return newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: gateway}}, nil, nil, io.Discard)
}

func TestNoticesDroppedOnAFullQueueFromNotifyGatewaysAreReportedOnceWithTheirTotal(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver := undeliveredDriver(gateway)
	fillNoticeQueue(driver)
	for range 5 {
		driver.notifyGateways(t.Context(), contracts.Notice{Code: contracts.CodeCompacted}, nil)
	}
	driver.flushUndelivered(t.Context())
	driver.flushUndelivered(t.Context())
	if got := undeliveredCountsOf(gateway); !slices.Equal(got, []int{5}) {
		t.Fatalf("reported counts = %v, want one report of 5", got)
	}
}

func TestNoticesDroppedOnAFullQueueFromTellAllGatewaysAreReportedOnceWithTheirTotal(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver := undeliveredDriver(gateway)
	fillNoticeQueue(driver)
	for range 3 {
		driver.tellAllGateways(t.Context(), contracts.Notice{Code: contracts.CodeCompacted})
	}
	driver.flushUndelivered(t.Context())
	if got := undeliveredCountsOf(gateway); !slices.Equal(got, []int{3}) {
		t.Fatalf("reported counts = %v, want one report of 3", got)
	}
}

func TestEventsWithTextDroppedOnAFullRelayQueueAreReportedOnceWithTheirTotal(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver := undeliveredDriver(gateway)
	fillRelayQueue(driver, gateway)
	notice := contracts.Notice{Code: contracts.CodeCompacted}
	for range 4 {
		driver.relayToGateways(t.Context(), contracts.Event{T: eventwire.EventProject, Notice: &notice})
	}
	driver.flushUndelivered(t.Context())
	driver.flushUndelivered(t.Context())
	if got := undeliveredCountsOf(gateway); !slices.Equal(got, []int{4}) {
		t.Fatalf("reported counts = %v, want one report of 4", got)
	}
}

func TestAnEventWithoutTextDroppedOnAFullRelayQueueIsNotCounted(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver := undeliveredDriver(gateway)
	fillRelayQueue(driver, gateway)
	driver.relayToGateways(t.Context(), contracts.Event{T: eventwire.EventProject, Project: "lib"})
	driver.flushUndelivered(t.Context())
	if got := undeliveredCountsOf(gateway); len(got) != 0 {
		t.Fatalf("reported counts = %v, want none for an event without text", got)
	}
}

func TestPendingUndeliveredNoticesAreReportedAtTheStopOnce(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver := undeliveredDriver(gateway)
	fillNoticeQueue(driver)
	for range 2 {
		driver.notifyGateways(t.Context(), contracts.Notice{Code: contracts.CodeCompacted}, nil)
	}
	driver.stopHeld(t.Context())
	driver.flushUndelivered(t.Context())
	if got := undeliveredCountsOf(gateway); !slices.Equal(got, []int{2}) {
		t.Fatalf("reported counts = %v, want one report of 2 at the stop", got)
	}
}

func TestAnUndeliveredNoticeAfterTheStopIsReportedAtOnce(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver := undeliveredDriver(gateway)
	driver.stopHeld(t.Context())
	driver.countUndelivered(t.Context(), 0, contracts.GatewaySet{Gateway: gateway})
	if got := undeliveredCountsOf(gateway); !slices.Equal(got, []int{1}) {
		t.Fatalf("reported counts = %v, want one report of 1 after the stop", got)
	}
}
