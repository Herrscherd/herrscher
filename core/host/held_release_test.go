package host

import (
	"context"
	"io"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func releasingQuietDriver(t *testing.T, gateway contracts.Gateway) (*sessionDriver, *func()) {
	t.Helper()
	var release func()
	table := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	table.quiet = noticeGate{store: storeWithWindow(t, windowAroundNoon()), now: quietNoon, after: func(_ time.Duration, fire func()) { release = fire }}
	driver := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: gateway}}, nil, nil, io.Discard)
	table.register("s1", driver)
	return driver, &release
}

func scriptedDeadlines(t *testing.T, driver *sessionDriver) chan chan time.Time {
	t.Helper()
	requests := make(chan chan time.Time, 16)
	driver.held.mu.Lock()
	driver.held.deadline = func() <-chan time.Time {
		fire := make(chan time.Time)
		requests <- fire
		return fire
	}
	driver.held.mu.Unlock()
	return requests
}

func awaitDeadline(t *testing.T, requests chan chan time.Time) chan time.Time {
	t.Helper()
	select {
	case fire := <-requests:
		return fire
	case <-time.After(5 * time.Second):
		t.Fatal("the release did not ask for a deadline")
		return nil
	}
}

func fillRelayQueue(driver *sessionDriver, gateway contracts.Gateway) {
	for range cap(driver.relays) {
		driver.relays <- relayedEvent{index: 0, gateway: contracts.GatewaySet{Gateway: gateway}, event: contracts.Event{T: eventwire.EventProject, Text: "pad"}, bypassElsewhere: true, released: true}
	}
}

func countNoticeEvents(gateway *emittingNoticeGateway) int {
	count := 0
	for index := range gateway.events {
		if notice := gateway.events[index].Notice; notice != nil && notice.Code != contracts.CodeHeldNoticesLost {
			count++
		}
	}
	return count
}

func lossCounts(gateway *emittingNoticeGateway) []int {
	var counts []int
	for index := range gateway.events {
		notice := gateway.events[index].Notice
		if notice == nil || notice.Code != contracts.CodeHeldNoticesLost {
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

func drainReleased(t *testing.T, driver *sessionDriver, done func() bool) {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for !done() {
		select {
		case relay := <-driver.relays:
			driver.relayEvent(t.Context(), relay)
		case <-deadline:
			t.Fatal("the held texts did not reach the gateway at the end of the quiet window")
		}
	}
}

func holdNoticesAt(t *testing.T, driver *sessionDriver, gateway contracts.Gateway, index, count int) {
	t.Helper()
	for range count {
		notice := accountNotice()
		driver.relayEvent(t.Context(), relayedEvent{index: index, gateway: contracts.GatewaySet{Gateway: gateway}, event: contracts.Event{T: eventwire.EventProject, Notice: &notice}, bypassElsewhere: true, notice: &notice})
	}
}

func TestQuietWindowReleasesEveryHeldNoticeWhenTheRelayQueueIsFull(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, release := releasingQuietDriver(t, gateway)
	fillRelayQueue(driver, gateway)
	holdNoticesAt(t, driver, gateway, 0, 40)

	go (*release)()
	drainReleased(t, driver, func() bool { return countNoticeEvents(gateway) == 40 })
	if counts := lossCounts(gateway); len(counts) != 0 {
		t.Fatalf("%d loss notices for forty notices that all fit the queue, want none: %v", len(counts), counts)
	}
}

func TestQuietWindowCountsTheNoticesBeyondTheHeldBoundAndReportsThem(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, release := releasingQuietDriver(t, gateway)
	holdNoticesAt(t, driver, gateway, 0, maxHeldTexts+44)

	go (*release)()
	drainReleased(t, driver, func() bool {
		return countNoticeEvents(gateway) == maxHeldTexts && len(lossCounts(gateway)) == 1
	})
	if counts := lossCounts(gateway); counts[0] != 44 {
		t.Fatalf("the loss notice counts %d, want the 44 notices lost beyond the bound", counts[0])
	}
}

func TestAHeldTextWhoseDeadlineIsMissedIsCountedAndReported(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, release := releasingQuietDriver(t, gateway)
	requests := scriptedDeadlines(t, driver)
	fillRelayQueue(driver, gateway)
	holdNoticesAt(t, driver, gateway, 0, 3)

	go (*release)()
	close(awaitDeadline(t, requests))
	drainReleased(t, driver, func() bool { return len(lossCounts(gateway)) == 1 })
	if delivered := countNoticeEvents(gateway); delivered != 0 {
		t.Fatalf("%d notices reached the gateway after their deadline was missed, want none", delivered)
	}
	if counts := lossCounts(gateway); counts[0] != 3 {
		t.Fatalf("the loss notice counts %d, want the 3 notices whose deadline was missed", counts[0])
	}
}

func TestOneDeadlineCoversEveryHeldTextOfAGateway(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, release := releasingQuietDriver(t, gateway)
	requests := scriptedDeadlines(t, driver)
	fillRelayQueue(driver, gateway)
	holdNoticesAt(t, driver, gateway, 0, 40)

	go (*release)()
	close(awaitDeadline(t, requests))
	drainReleased(t, driver, func() bool { return len(lossCounts(gateway)) == 1 })
	if extra := len(requests); extra != 0 {
		t.Fatalf("%d more deadlines were requested for the same gateway, want one for the whole release", extra)
	}
	if counts := lossCounts(gateway); counts[0] != 40 {
		t.Fatalf("the loss notice counts %d, want the 40 notices after the first missed deadline", counts[0])
	}
}

func TestAGatewayReleaseDoesNotWaitForAnother(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, release := releasingQuietDriver(t, gateway)
	requests := scriptedDeadlines(t, driver)
	fillRelayQueue(driver, gateway)
	holdNoticesAt(t, driver, gateway, 0, 2)
	holdNoticesAt(t, driver, gateway, 1, 2)

	go (*release)()
	first := awaitDeadline(t, requests)
	second := awaitDeadline(t, requests)
	close(first)
	close(second)
	drainReleased(t, driver, func() bool { return len(lossCounts(gateway)) == 2 })
}

func TestTheLossReportIsNotDroppedWhenTheSessionSaidItElsewhere(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, release := releasingQuietDriver(t, gateway)
	requests := scriptedDeadlines(t, driver)
	fillRelayQueue(driver, gateway)
	holdNoticesAt(t, driver, gateway, 0, 3)

	go (*release)()
	close(awaitDeadline(t, requests))
	driver.saidElsewhere = true
	drainReleased(t, driver, func() bool { return len(lossCounts(gateway)) == 1 })
}

func TestStoppingTheSessionDoesNotWaitForTheReleaseDeadline(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, release := releasingQuietDriver(t, gateway)
	fillRelayQueue(driver, gateway)
	holdNoticesAt(t, driver, gateway, 0, 2)
	ctx, stop := context.WithCancel(t.Context())
	driver.setHeldLifetime(ctx)

	(*release)()
	stop()
	joined := make(chan struct{})
	go func() {
		driver.stopHeld(t.Context())
		close(joined)
	}()
	select {
	case <-joined:
	case <-time.After(5 * time.Second):
		t.Fatal("the session stopped but its release goroutines waited for the deadline")
	}
}

func TestStopHeldReturnsOnlyAfterAReleaseGoroutineHasFinished(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, _ := releasingQuietDriver(t, gateway)
	fillRelayQueue(driver, gateway)
	ctx, stop := context.WithCancel(t.Context())
	driver.setHeldLifetime(ctx)
	gate := make(chan struct{})
	never := make(chan time.Time)
	item := heldItem{index: 0, gateway: contracts.GatewaySet{Gateway: gateway}, relay: &relayedEvent{index: 0, gateway: contracts.GatewaySet{Gateway: gateway}, event: contracts.Event{T: eventwire.EventProject}}}
	driver.goRelease(func() {
		driver.sendHeld(item, never, ctx.Done())
		<-gate
	})

	stop()
	returned := make(chan struct{})
	go func() {
		driver.stopHeld(ctx)
		close(returned)
	}()
	select {
	case <-returned:
		t.Fatal("stopHeld returned while a release goroutine was still running")
	case <-time.After(2 * time.Second):
	}
	close(gate)
	select {
	case <-returned:
	case <-time.After(5 * time.Second):
		t.Fatal("stopHeld did not return once the release goroutine finished")
	}
}

func TestStopReportsTheNoticesItStillHolds(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, _ := releasingQuietDriver(t, gateway)
	holdNoticesAt(t, driver, gateway, 0, 3)

	driver.stopHeld(t.Context())
	if counts := lossCounts(gateway); len(counts) != 1 || counts[0] != 3 {
		t.Fatalf("the session stopped holding 3 notices, the gateway got loss counts %v, want [3]", counts)
	}
}

func TestRunEndsTheHeldLifetime(t *testing.T) {
	driver := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", nil, nil, nil, io.Discard)
	parent, cancel := context.WithCancel(t.Context())
	returned := make(chan struct{})
	go func() {
		driver.run(parent)
		close(returned)
	}()
	cancel()
	select {
	case <-returned:
	case <-time.After(5 * time.Second):
		t.Fatal("run did not return once its context was cancelled")
	}
	driver.held.mu.Lock()
	done := driver.held.done
	driver.held.mu.Unlock()
	select {
	case <-done:
	default:
		t.Fatal("the held lifetime is still open after run returned")
	}
}
