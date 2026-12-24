package host

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/eventwire"
)

func releasingQuietDriver(t *testing.T, gateway contracts.Gateway) (*sessionDriver, *func()) {
	t.Helper()
	var release func()
	table := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	table.quiet = noticeGate{store: storeWithWindow(t, windowAroundNoon()), now: quietNoon, after: func(_ time.Duration, fire func()) { release = fire }}
	driver := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "s1", []contracts.GatewaySet{{Gateway: gateway}}, nil, nil, io.Discard)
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
		driver.relays <- relayedEvent{index: 0, gateway: contracts.GatewaySet{Gateway: gateway}, event: contracts.Event{T: eventwire.EventProject, Text: "pad"}, bypassElsewhere: true}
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
	synctest.Test(t, func(t *testing.T) {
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
			driver.stopHeld(t.Context())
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
	})
}

func sumLossCounts(gateway *emittingNoticeGateway) int {
	total := 0
	for _, count := range lossCounts(gateway) {
		total += count
	}
	return total
}

func TestANoticeHeldAfterTheStopIsLoggedNotHeld(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, _ := releasingQuietDriver(t, gateway)
	var logged bytes.Buffer
	driver.noticeLog = slog.New(slog.NewTextHandler(&logged, nil))
	driver.stopHeld(t.Context())

	driver.holdNotice(t.Context(), noticeDelivery{index: 0, gateway: contracts.GatewaySet{Gateway: gateway}, notice: accountNotice()})
	if !strings.Contains(logged.String(), "held notice arrived after the session stopped") {
		t.Fatalf("a notice held after the stop left no trace in the log: %q", logged.String())
	}
	driver.held.mu.Lock()
	held := len(driver.held.items)
	driver.held.mu.Unlock()
	if held != 0 {
		t.Fatalf("a notice held after the stop stayed in the held list (%d items), want none", held)
	}
	if total := sumLossCounts(gateway); total != 1 {
		t.Fatalf("a notice held after the stop was not counted for the gateway: told %d lost, want 1", total)
	}
}

func TestAnExpiredDeadlineWithAFreeQueueSendsNothing(t *testing.T) {
	for range 200 {
		gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
		driver, _ := releasingQuietDriver(t, gateway)
		expired := make(chan time.Time)
		close(expired)
		driver.held.mu.Lock()
		driver.held.deadline = func() <-chan time.Time { return expired }
		driver.held.mu.Unlock()
		held := contracts.GatewaySet{Gateway: gateway}
		group := []heldItem{
			{index: 0, gateway: held, relay: &relayedEvent{index: 0, gateway: held, event: contracts.Event{T: eventwire.EventProject, Text: "late"}}},
			{index: 0, gateway: held, relay: &relayedEvent{index: 0, gateway: held, event: contracts.Event{T: eventwire.EventProject, Text: "later"}}},
		}

		driver.releaseGateway(make(chan struct{}), group, nil)

		if queued := len(driver.relays); queued != 1 {
			t.Fatalf("%d relays queued for two texts whose deadline had passed, want only the loss report", queued)
		}
		report := <-driver.relays
		if report.lost != 2 || report.notice != nil || report.event.Text != "" {
			t.Fatalf("the report is %+v, want one loss of 2 and no text", report)
		}
	}
}

func TestAHeldTextReleasedAfterTheStopIsCountedOnce(t *testing.T) {
	for range 200 {
		gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
		driver, _ := releasingQuietDriver(t, gateway)
		ctx, stop := context.WithCancel(t.Context())
		driver.setHeldLifetime(ctx)
		stop()
		held := contracts.GatewaySet{Gateway: gateway}
		group := []heldItem{{index: 0, gateway: held, relay: &relayedEvent{index: 0, gateway: held, event: contracts.Event{T: eventwire.EventProject, Text: "held"}}}}
		driver.goRelease(func() { driver.releaseGateway(ctx.Done(), group, nil) })
		driver.stopHeld(t.Context())

		if total := sumLossCounts(gateway); total != 1 {
			t.Fatalf("a held text released after the stop was told %d lost, want exactly 1", total)
		}
	}
}

func TestAPumpAfterTheStopDeliversNothingAndCountsWhatItDrops(t *testing.T) {
	for range 200 {
		gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
		driver, _ := releasingQuietDriver(t, gateway)
		ctx, stop := context.WithCancel(t.Context())
		driver.setHeldLifetime(ctx)
		held := contracts.GatewaySet{Gateway: gateway}
		driver.relays <- relayedEvent{index: 0, gateway: held, event: contracts.Event{T: eventwire.EventProject, Text: "queued"}, bypassElsewhere: true, released: true}
		stop()
		driver.pump(ctx)
		driver.stopHeld(t.Context())

		if delivered := countTexts(gateway, "queued"); delivered != 0 {
			t.Fatalf("%d texts delivered after the session stopped, want none", delivered)
		}
		if total := sumLossCounts(gateway); total != 1 {
			t.Fatalf("a text left in the relay queue at the stop was told %d lost, want exactly 1", total)
		}
	}
}

func countTexts(gateway *emittingNoticeGateway, text string) int {
	count := 0
	for index := range gateway.events {
		if gateway.events[index].Text == text {
			count++
		}
	}
	return count
}

func TestAFallbackBlockedOnAFullQueueIsCountedWhenTheSessionStops(t *testing.T) {
	for range 200 {
		gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
		driver, _ := releasingQuietDriver(t, gateway)
		fillRelayQueue(driver, gateway)
		ctx, stop := context.WithCancel(t.Context())
		driver.setHeldLifetime(ctx)
		notice := accountNotice()
		delivery := noticeDelivery{sink: refusingNoticeSink{}, lang: fixedLanguageSource(i18n.French), index: 0, gateway: contracts.GatewaySet{Gateway: gateway}, notice: notice, released: true, fallback: func() contracts.Event { return contracts.Event{T: eventwire.EventProject, Notice: &notice} }}
		finished := make(chan struct{})
		go func() {
			driver.deliverNotice(ctx, delivery)
			close(finished)
		}()
		stop()
		select {
		case <-finished:
		case <-time.After(5 * time.Second):
			t.Fatal("a fallback blocked on a full queue outlived the session stop")
		}
		driver.stopHeld(t.Context())

		if want := cap(driver.relays) + 1; sumLossCounts(gateway) != want {
			t.Fatalf("a fallback blocked on a full queue when the session stopped was told %d lost, want %d counted once", sumLossCounts(gateway), want)
		}
	}
}

func TestANoticeFallbackAfterTheStopIsCountedNotQueued(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, _ := releasingQuietDriver(t, gateway)
	driver.stopHeld(t.Context())

	notice := accountNotice()
	driver.relayNotice(context.Background(), relayedEvent{index: 0, gateway: contracts.GatewaySet{Gateway: gateway}, event: contracts.Event{T: eventwire.EventProject, Notice: &notice}, notice: &notice})

	if queued := len(driver.relays); queued != 0 {
		t.Fatalf("%d relays queued after the stop, nothing drains them any more, want none", queued)
	}
	if total := sumLossCounts(gateway); total != 1 {
		t.Fatalf("a fallback written after the stop was told %d lost, want 1", total)
	}
}

func TestANoticeWrittenAfterTheStopIsCountedNotQueued(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, _ := releasingQuietDriver(t, gateway)
	driver.stopHeld(t.Context())

	notice := accountNotice()
	driver.relayToGateways(t.Context(), contracts.Event{T: eventwire.EventProject, Notice: &notice})
	driver.sendNoticeDelivery(t.Context(), noticeDelivery{index: 0, gateway: contracts.GatewaySet{Gateway: gateway}, notice: notice})

	if queued := len(driver.relays) + len(driver.notices); queued != 0 {
		t.Fatalf("%d texts were queued after the stop, nothing drains them any more, want none", queued)
	}
	if total := sumLossCounts(gateway); total != 2 {
		t.Fatalf("two notices were written after the stop, the gateway was told %d lost, want 2", total)
	}
}

func TestAHeldRelayAfterTheStopIsCounted(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, _ := releasingQuietDriver(t, gateway)
	driver.stopHeld(t.Context())

	notice := accountNotice()
	driver.holdRelay(t.Context(), relayedEvent{index: 0, gateway: contracts.GatewaySet{Gateway: gateway}, event: contracts.Event{T: eventwire.EventProject, Notice: &notice}})
	if held := len(driver.held.items); held != 0 {
		t.Fatalf("a relay held after the stop stayed in the held list (%d items), want none", held)
	}
	if total := sumLossCounts(gateway); total != 1 {
		t.Fatalf("a relay carrying a notice was held after the stop: the gateway was told %d lost, want 1", total)
	}
}

func TestStopNeverLosesANoticeTheReleaseWasSending(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, release := releasingQuietDriver(t, gateway)
	holdNoticesAt(t, driver, gateway, 0, 2)

	(*release)()
	driver.stopHeld(t.Context())
	if total := sumLossCounts(gateway); total != 2 {
		t.Fatalf("two notices were released into the stop, the gateway was told %d lost, want 2", total)
	}
}

func TestTheStopCountsEachCutNoticeExactlyOnce(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, release := releasingQuietDriver(t, gateway)
	requests := scriptedDeadlines(t, driver)
	fillRelayQueue(driver, gateway)
	ctx, stop := context.WithCancel(t.Context())
	driver.setHeldLifetime(ctx)
	holdNoticesAt(t, driver, gateway, 0, 2)

	go (*release)()
	close(awaitDeadline(t, requests))
	stop()
	driver.stopHeld(t.Context())
	if want := cap(driver.relays) + 2; sumLossCounts(gateway) != want {
		t.Fatalf("the relay queue and two notices were cut at the stop, the gateway was told %d lost, want %d counted once", sumLossCounts(gateway), want)
	}
}

type blockingNoticeGateway struct {
	*noticeGateway

	gate chan struct{}
}

func (g *blockingNoticeGateway) Emit(contracts.Event) {
	<-g.gate
}

func TestAStopBoundsAGatewayThatDoesNotTakeTheReport(t *testing.T) {
	gateway := &blockingNoticeGateway{noticeGateway: newNoticeGateway(), gate: make(chan struct{})}
	t.Cleanup(func() { close(gateway.gate) })
	driver, _ := releasingQuietDriver(t, gateway)
	driver.holdNotice(t.Context(), noticeDelivery{index: 0, gateway: contracts.GatewaySet{Gateway: gateway}, notice: accountNotice()})

	returned := make(chan struct{})
	go func() {
		driver.stopHeld(t.Context())
		close(returned)
	}()
	select {
	case <-returned:
	case <-time.After(flightGuard):
		t.Fatal("a gateway that never takes the report held up the session stop")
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
	driver := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "s1", nil, nil, nil, io.Discard)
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
	select {
	case <-driver.heldDone():
	case <-time.After(5 * time.Second):
		t.Fatal("the held lifetime is still open after run returned")
	}
}

func TestALossReportQueuedBeforeTheStopIsCountedOnce(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, _ := releasingQuietDriver(t, gateway)
	ctx, stop := context.WithCancel(t.Context())
	driver.setHeldLifetime(ctx)

	driver.reportLoss(ctx.Done(), 0, contracts.GatewaySet{Gateway: gateway}, 2)
	stop()
	driver.stopHeld(t.Context())
	if total := sumLossCounts(gateway); total != 2 {
		t.Fatalf("a loss report of 2 queued before the stop was counted %d times, want 2", total)
	}
}

type refusingNoticeSink struct{}

func (refusingNoticeSink) Notify(context.Context, contracts.Conversation, i18n.Language, contracts.Notice) (contracts.MessageID, error) {
	return "", errors.New("gateway down")
}

func TestANoticeQueuedAtTheStopIsCountedOnce(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, _ := releasingQuietDriver(t, gateway)
	ctx, stop := context.WithCancel(t.Context())
	driver.setHeldLifetime(ctx)
	queued, _ := driver.offerNotice(noticeDelivery{index: 0, gateway: contracts.GatewaySet{Gateway: gateway}, notice: accountNotice()})
	if !queued {
		t.Fatal("the notice was not queued before the stop")
	}
	stop()
	driver.stopHeld(t.Context())

	if total := sumLossCounts(gateway); total != 1 {
		t.Fatalf("a notice queued when the session stopped was told %d lost, want exactly 1", total)
	}
}

func TestAReleasedHeldNoticeWhoseDeliveryFailsIsCountedOnce(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, _ := releasingQuietDriver(t, gateway)
	ctx, stop := context.WithCancel(t.Context())
	driver.setHeldLifetime(ctx)
	driver.deliverNotice(ctx, noticeDelivery{sink: refusingNoticeSink{}, lang: fixedLanguageSource(i18n.French), index: 0, gateway: contracts.GatewaySet{Gateway: gateway}, notice: accountNotice(), released: true})
	stop()
	driver.stopHeld(t.Context())

	if total := sumLossCounts(gateway); total != 1 {
		t.Fatalf("a released held notice whose delivery failed was told %d lost, want exactly 1", total)
	}
}

type countingNoticeSink struct {
	calls atomic.Int64
}

func (s *countingNoticeSink) Notify(context.Context, contracts.Conversation, i18n.Language, contracts.Notice) (contracts.MessageID, error) {
	s.calls.Add(1)
	return "", nil
}

func TestANoticeQueuedWhenTheSessionStopsIsCountedNotSent(t *testing.T) {
	for range 50 {
		gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
		driver, _ := releasingQuietDriver(t, gateway)
		sink := &countingNoticeSink{}
		const queued = 8
		for range queued {
			if ok, _ := driver.offerNotice(noticeDelivery{sink: sink, lang: fixedLanguageSource(i18n.French), index: 0, gateway: contracts.GatewaySet{Gateway: gateway}, notice: accountNotice(), released: true}); !ok {
				t.Fatal("the notice was not queued before the stop")
			}
		}
		ctx, stop := context.WithCancel(t.Context())
		stop()
		driver.deliverNotices(ctx)
		driver.stopHeld(t.Context())

		if calls := sink.calls.Load(); calls != 0 {
			t.Fatalf("%d notices queued at the stop were sent, want none", calls)
		}
		if total := sumLossCounts(gateway); total != queued {
			t.Fatalf("%d notices queued at the stop were told lost, want exactly %d", total, queued)
		}
	}
}

func TestSetHeldLifetimeTwiceDoesNotPanic(t *testing.T) {
	gateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, _ := releasingQuietDriver(t, gateway)
	ctx, stop := context.WithCancel(t.Context())
	driver.setHeldLifetime(ctx)
	driver.setHeldLifetime(ctx)
	stop()
	select {
	case <-driver.heldDone():
	case <-time.After(5 * time.Second):
		t.Fatal("the held lifetime did not end with its context")
	}
}
