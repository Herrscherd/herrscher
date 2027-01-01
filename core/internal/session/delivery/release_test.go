package delivery

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/internal/testsupport/eventview"
)

func scriptedDeadlines(t *testing.T, driver *Delivery) chan chan time.Time {
	t.Helper()
	requests := make(chan chan time.Time, 16)
	driver.mu.Lock()
	driver.needs.After = func(time.Duration) <-chan time.Time {
		fire := make(chan time.Time)
		requests <- fire
		return fire
	}
	driver.mu.Unlock()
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

func fillRelayQueue(driver *Delivery, chatGateway gateway.Gateway) {
	for range cap(driver.relays) {
		driver.relays <- Relay{room: roomAt(0, chatGateway), event: contracts.Event{Body: contracts.ProjectEvent{Project: "pad"}}, bypassElsewhere: true}
	}
}

func countNoticeEvents(chatGateway *emittingNoticeGateway) int {
	count := 0
	for index := range chatGateway.events {
		if notice := eventview.Of(chatGateway.events[index]).Notice; notice != nil && notice.Code != contracts.CodeHeldNoticesLost {
			count++
		}
	}
	return count
}

func lossCounts(chatGateway *emittingNoticeGateway) []int {
	var counts []int
	for index := range chatGateway.events {
		notice := eventview.Of(chatGateway.events[index]).Notice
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

func drainReleased(t *testing.T, driver *Delivery, done func() bool) {
	t.Helper()
	drainReleasedWhile(t, driver, false, done)
}

func drainReleasedWhile(t *testing.T, driver *Delivery, saidElsewhere bool, done func() bool) {
	t.Helper()
	deadline := time.After(10 * time.Second)
	for !done() {
		select {
		case relay := <-driver.relays:
			driver.Show(t.Context(), relay, saidElsewhere)
		case <-deadline:
			t.Fatal("the held texts did not reach the gateway at the end of the quiet window")
		}
	}
}

func holdNoticesAt(t *testing.T, driver *Delivery, chatGateway gateway.Gateway, index, count int) {
	t.Helper()
	for range count {
		notice := accountNotice()
		driver.Show(t.Context(), Relay{room: roomAt(index, chatGateway), event: contracts.Event{Body: contracts.ProjectEvent{Notice: &notice}}, bypassElsewhere: true, notice: &notice}, false)
	}
}

func TestQuietWindowReleasesEveryHeldNoticeWhenTheRelayQueueIsFull(t *testing.T) {
	chatGateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, hours := quietDelivery(chatGateway)
	fillRelayQueue(driver, chatGateway)
	holdNoticesAt(t, driver, chatGateway, 0, 40)

	go hours.end()
	drainReleased(t, driver, func() bool { return countNoticeEvents(chatGateway) == 40 })
	if counts := lossCounts(chatGateway); len(counts) != 0 {
		t.Fatalf("%d loss notices for forty notices that all fit the queue, want none: %v", len(counts), counts)
	}
}

func TestQuietWindowCountsTheNoticesBeyondTheHeldBoundAndReportsThem(t *testing.T) {
	chatGateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, hours := quietDelivery(chatGateway)
	holdNoticesAt(t, driver, chatGateway, 0, maxHeld+44)

	go hours.end()
	drainReleased(t, driver, func() bool {
		return countNoticeEvents(chatGateway) == maxHeld && len(lossCounts(chatGateway)) == 1
	})
	if counts := lossCounts(chatGateway); counts[0] != 44 {
		t.Fatalf("the loss notice counts %d, want the 44 notices lost beyond the bound", counts[0])
	}
}

func TestAHeldTextWhoseDeadlineIsMissedIsCountedAndReported(t *testing.T) {
	chatGateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, hours := quietDelivery(chatGateway)
	requests := scriptedDeadlines(t, driver)
	fillRelayQueue(driver, chatGateway)
	holdNoticesAt(t, driver, chatGateway, 0, 3)

	go hours.end()
	close(awaitDeadline(t, requests))
	drainReleased(t, driver, func() bool { return len(lossCounts(chatGateway)) == 1 })
	if delivered := countNoticeEvents(chatGateway); delivered != 0 {
		t.Fatalf("%d notices reached the gateway after their deadline was missed, want none", delivered)
	}
	if counts := lossCounts(chatGateway); counts[0] != 3 {
		t.Fatalf("the loss notice counts %d, want the 3 notices whose deadline was missed", counts[0])
	}
}

func TestOneDeadlineCoversEveryHeldTextOfAGateway(t *testing.T) {
	chatGateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, hours := quietDelivery(chatGateway)
	requests := scriptedDeadlines(t, driver)
	fillRelayQueue(driver, chatGateway)
	holdNoticesAt(t, driver, chatGateway, 0, 40)

	go hours.end()
	close(awaitDeadline(t, requests))
	drainReleased(t, driver, func() bool { return len(lossCounts(chatGateway)) == 1 })
	if extra := len(requests); extra != 0 {
		t.Fatalf("%d more deadlines were requested for the same gateway, want one for the whole release", extra)
	}
	if counts := lossCounts(chatGateway); counts[0] != 40 {
		t.Fatalf("the loss notice counts %d, want the 40 notices after the first missed deadline", counts[0])
	}
}

func TestAGatewayReleaseDoesNotWaitForAnother(t *testing.T) {
	chatGateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, hours := quietDelivery(chatGateway)
	requests := scriptedDeadlines(t, driver)
	fillRelayQueue(driver, chatGateway)
	holdNoticesAt(t, driver, chatGateway, 0, 2)
	holdNoticesAt(t, driver, chatGateway, 1, 2)

	go hours.end()
	first := awaitDeadline(t, requests)
	second := awaitDeadline(t, requests)
	close(first)
	close(second)
	drainReleased(t, driver, func() bool { return len(lossCounts(chatGateway)) == 2 })
}

func TestTheLossReportIsNotDroppedWhenTheSessionSaidItElsewhere(t *testing.T) {
	chatGateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, hours := quietDelivery(chatGateway)
	requests := scriptedDeadlines(t, driver)
	fillRelayQueue(driver, chatGateway)
	holdNoticesAt(t, driver, chatGateway, 0, 3)

	go hours.end()
	close(awaitDeadline(t, requests))
	drainReleasedWhile(t, driver, true, func() bool { return len(lossCounts(chatGateway)) == 1 })
}

func TestStoppingTheSessionDoesNotWaitForTheReleaseDeadline(t *testing.T) {
	chatGateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, hours := quietDelivery(chatGateway)
	fillRelayQueue(driver, chatGateway)
	holdNoticesAt(t, driver, chatGateway, 0, 2)
	ctx, stop := context.WithCancel(t.Context())
	driver.liveUntil(ctx)

	hours.end()
	stop()
	joined := make(chan struct{})
	go func() {
		driver.Stop(t.Context())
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
		chatGateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
		driver, _ := quietDelivery(chatGateway)
		fillRelayQueue(driver, chatGateway)
		ctx, stop := context.WithCancel(t.Context())
		driver.liveUntil(ctx)
		gate := make(chan struct{})
		never := make(chan time.Time)
		item := heldItem{room: roomAt(0, chatGateway), relay: &Relay{room: roomAt(0, chatGateway), event: contracts.Event{Body: contracts.ProjectEvent{}}}}
		driver.goRelease(func() {
			driver.requeue(item, never)
			<-gate
		})

		stop()
		returned := make(chan struct{})
		go func() {
			driver.Stop(t.Context())
			close(returned)
		}()
		select {
		case <-returned:
			t.Fatal("Stop returned while a release goroutine was still running")
		case <-time.After(2 * time.Second):
		}
		close(gate)
		select {
		case <-returned:
		case <-time.After(5 * time.Second):
			t.Fatal("Stop did not return once the release goroutine finished")
		}
	})
}

func sumLossCounts(chatGateway *emittingNoticeGateway) int {
	total := 0
	for _, count := range lossCounts(chatGateway) {
		total += count
	}
	return total
}

func TestANoticeHeldAfterTheStopIsLoggedNotHeld(t *testing.T) {
	chatGateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, _ := quietDelivery(chatGateway)
	var logged bytes.Buffer
	driver.log = slog.New(slog.NewTextHandler(&logged, nil))
	driver.Stop(t.Context())

	driver.holdNotice(t.Context(), noticeDelivery{room: roomAt(0, chatGateway), notice: accountNotice()})
	if !strings.Contains(logged.String(), "held text arrived after the session stopped") {
		t.Fatalf("a notice held after the stop left no trace in the log: %q", logged.String())
	}
	driver.mu.Lock()
	held := len(driver.held)
	driver.mu.Unlock()
	if held != 0 {
		t.Fatalf("a notice held after the stop stayed in the held list (%d items), want none", held)
	}
	if total := sumLossCounts(chatGateway); total != 1 {
		t.Fatalf("a notice held after the stop was not counted for the gateway: told %d lost, want 1", total)
	}
}

func TestAnExpiredDeadlineWithAFreeQueueSendsNothing(t *testing.T) {
	for range 200 {
		chatGateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
		driver, _ := quietDelivery(chatGateway)
		expired := make(chan time.Time)
		close(expired)
		driver.mu.Lock()
		driver.needs.After = func(time.Duration) <-chan time.Time { return expired }
		driver.mu.Unlock()
		held := roomAt(0, chatGateway)
		group := []heldItem{
			{room: held, relay: &Relay{room: held, event: contracts.Event{Body: contracts.ProjectEvent{Project: "late"}}}},
			{room: held, relay: &Relay{room: held, event: contracts.Event{Body: contracts.ProjectEvent{Project: "later"}}}},
		}

		driver.releaseRoom(&release{room: held, items: group})

		if queued := len(driver.relays); queued != 1 {
			t.Fatalf("%d relays queued for two texts whose deadline had passed, want only the loss report", queued)
		}
		report := <-driver.relays
		if report.lost != 2 || report.notice != nil || eventview.Of(report.event).Text != "" {
			t.Fatalf("the report is %+v, want one loss of 2 and no text", report)
		}
	}
}

func TestAHeldTextReleasedAfterTheStopIsCountedOnce(t *testing.T) {
	for range 200 {
		chatGateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
		driver, _ := quietDelivery(chatGateway)
		ctx, stop := context.WithCancel(t.Context())
		driver.liveUntil(ctx)
		stop()
		held := roomAt(0, chatGateway)
		group := []heldItem{{room: held, relay: &Relay{room: held, event: contracts.Event{Body: contracts.ProjectEvent{Project: "held"}}}}}
		driver.goRelease(func() { driver.releaseRoom(&release{room: held, items: group}) })
		driver.Stop(t.Context())

		if total := sumLossCounts(chatGateway); total != 1 {
			t.Fatalf("a held text released after the stop was told %d lost, want exactly 1", total)
		}
	}
}

func TestAPumpAfterTheStopDeliversNothingAndCountsWhatItDrops(t *testing.T) {
	for range 200 {
		chatGateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
		driver, _ := quietDelivery(chatGateway)
		ctx, stop := context.WithCancel(t.Context())
		driver.liveUntil(ctx)
		held := roomAt(0, chatGateway)
		driver.relays <- Relay{room: held, event: contracts.Event{Body: contracts.ProjectEvent{Project: "queued"}}, bypassElsewhere: true, released: true}
		stop()
		driver.Show(ctx, <-driver.relays, false)
		driver.Stop(t.Context())

		if delivered := countTexts(chatGateway, "queued"); delivered != 0 {
			t.Fatalf("%d texts delivered after the session stopped, want none", delivered)
		}
		if total := sumLossCounts(chatGateway); total != 1 {
			t.Fatalf("a text left in the relay queue at the stop was told %d lost, want exactly 1", total)
		}
	}
}

func countTexts(chatGateway *emittingNoticeGateway, text string) int {
	count := 0
	for index := range chatGateway.events {
		if eventview.Of(chatGateway.events[index]).Text == text {
			count++
		}
	}
	return count
}

func TestAFallbackBlockedOnAFullQueueIsCountedWhenTheSessionStops(t *testing.T) {
	for range 200 {
		chatGateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
		driver, _ := quietDelivery(chatGateway)
		fillRelayQueue(driver, chatGateway)
		ctx, stop := context.WithCancel(t.Context())
		driver.liveUntil(ctx)
		notice := accountNotice()
		delivery := noticeDelivery{sink: refusingNoticeSink{}, lang: inFrench, room: roomAt(0, chatGateway), notice: notice, released: true, fallback: func() contracts.Event { return contracts.Event{Body: contracts.ProjectEvent{Notice: &notice}} }}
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
		driver.Stop(t.Context())

		if want := cap(driver.relays) + 1; sumLossCounts(chatGateway) != want {
			t.Fatalf("a fallback blocked on a full queue when the session stopped was told %d lost, want %d counted once", sumLossCounts(chatGateway), want)
		}
	}
}

func TestANoticeFallbackAfterTheStopIsCountedNotQueued(t *testing.T) {
	chatGateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, _ := quietDelivery(chatGateway)
	driver.Stop(t.Context())

	notice := accountNotice()
	driver.relayOrWait(context.Background(), Relay{room: roomAt(0, chatGateway), event: contracts.Event{Body: contracts.ProjectEvent{Notice: &notice}}, notice: &notice})

	if queued := len(driver.relays); queued != 0 {
		t.Fatalf("%d relays queued after the stop, nothing drains them any more, want none", queued)
	}
	if total := sumLossCounts(chatGateway); total != 1 {
		t.Fatalf("a fallback written after the stop was told %d lost, want 1", total)
	}
}

func TestANoticeWrittenAfterTheStopIsCountedNotQueued(t *testing.T) {
	chatGateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, _ := quietDelivery(chatGateway)
	driver.Stop(t.Context())

	notice := accountNotice()
	driver.Relay(t.Context(), contracts.Event{Body: contracts.ProjectEvent{Notice: &notice}})
	driver.queueOrHold(t.Context(), noticeDelivery{room: roomAt(0, chatGateway), notice: notice})

	if queued := len(driver.relays) + len(driver.notices); queued != 0 {
		t.Fatalf("%d texts were queued after the stop, nothing drains them any more, want none", queued)
	}
	if total := sumLossCounts(chatGateway); total != 2 {
		t.Fatalf("two notices were written after the stop, the gateway was told %d lost, want 2", total)
	}
}

func TestAHeldRelayAfterTheStopIsCounted(t *testing.T) {
	chatGateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, _ := quietDelivery(chatGateway)
	driver.Stop(t.Context())

	notice := accountNotice()
	driver.holdAndShowState(t.Context(), Relay{room: roomAt(0, chatGateway), event: contracts.Event{Body: contracts.ProjectEvent{Notice: &notice}}})
	if held := len(driver.held); held != 0 {
		t.Fatalf("a relay held after the stop stayed in the held list (%d items), want none", held)
	}
	if total := sumLossCounts(chatGateway); total != 1 {
		t.Fatalf("a relay carrying a notice was held after the stop: the gateway was told %d lost, want 1", total)
	}
}

func TestStopNeverLosesANoticeTheReleaseWasSending(t *testing.T) {
	chatGateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, hours := quietDelivery(chatGateway)
	holdNoticesAt(t, driver, chatGateway, 0, 2)

	hours.end()
	driver.Stop(t.Context())
	if total := sumLossCounts(chatGateway); total != 2 {
		t.Fatalf("two notices were released into the stop, the gateway was told %d lost, want 2", total)
	}
}

func TestTheStopCountsEachCutNoticeExactlyOnce(t *testing.T) {
	chatGateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, hours := quietDelivery(chatGateway)
	requests := scriptedDeadlines(t, driver)
	fillRelayQueue(driver, chatGateway)
	ctx, stop := context.WithCancel(t.Context())
	driver.liveUntil(ctx)
	holdNoticesAt(t, driver, chatGateway, 0, 2)

	go hours.end()
	close(awaitDeadline(t, requests))
	stop()
	driver.Stop(t.Context())
	if want := cap(driver.relays) + 2; sumLossCounts(chatGateway) != want {
		t.Fatalf("the relay queue and two notices were cut at the stop, the gateway was told %d lost, want %d counted once", sumLossCounts(chatGateway), want)
	}
}

func TestAStopBoundsAGatewayThatDoesNotTakeTheReport(t *testing.T) {
	chatGateway := &blockingNoticeGateway{noticeGateway: newNoticeGateway(), gate: make(chan struct{})}
	t.Cleanup(func() { close(chatGateway.gate) })
	driver, _ := quietDelivery(chatGateway)
	driver.holdNotice(t.Context(), noticeDelivery{room: roomAt(0, chatGateway), notice: accountNotice()})

	returned := make(chan struct{})
	go func() {
		driver.Stop(t.Context())
		close(returned)
	}()
	select {
	case <-returned:
	case <-time.After(flightGuard):
		t.Fatal("a gateway that never takes the report held up the session stop")
	}
}

func TestStopReportsTheNoticesItStillHolds(t *testing.T) {
	chatGateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, _ := quietDelivery(chatGateway)
	holdNoticesAt(t, driver, chatGateway, 0, 3)

	driver.Stop(t.Context())
	if counts := lossCounts(chatGateway); len(counts) != 1 || counts[0] != 3 {
		t.Fatalf("the session stopped holding 3 notices, the gateway got loss counts %v, want [3]", counts)
	}
}

func TestADeliveryEndsWithTheContextItWasStartedWith(t *testing.T) {
	driver := deliveryTo()
	parent, cancel := context.WithCancel(t.Context())
	driver.Start(parent)
	returned := make(chan struct{})
	cancel()
	go func() {
		driver.Stop(t.Context())
		close(returned)
	}()
	select {
	case <-returned:
	case <-time.After(5 * time.Second):
		t.Fatal("stopping did not return once the context was cancelled")
	}
	select {
	case <-driver.done:
	case <-time.After(5 * time.Second):
		t.Fatal("the lifetime is still open after the stop")
	}
}

func TestALossReportQueuedBeforeTheStopIsCountedOnce(t *testing.T) {
	chatGateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, _ := quietDelivery(chatGateway)
	ctx, stop := context.WithCancel(t.Context())
	driver.liveUntil(ctx)

	driver.queueLoss(roomAt(0, chatGateway), 2)
	stop()
	driver.Stop(t.Context())
	if total := sumLossCounts(chatGateway); total != 2 {
		t.Fatalf("a loss report of 2 queued before the stop was counted %d times, want 2", total)
	}
}

func TestANoticeQueuedAtTheStopIsCountedOnce(t *testing.T) {
	chatGateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, _ := quietDelivery(chatGateway)
	ctx, stop := context.WithCancel(t.Context())
	driver.liveUntil(ctx)
	queued, _ := driver.queueNotice(noticeDelivery{room: roomAt(0, chatGateway), notice: accountNotice()})
	if !queued {
		t.Fatal("the notice was not queued before the stop")
	}
	stop()
	driver.Stop(t.Context())

	if total := sumLossCounts(chatGateway); total != 1 {
		t.Fatalf("a notice queued when the session stopped was told %d lost, want exactly 1", total)
	}
}

func TestAReleasedHeldNoticeWhoseDeliveryFailsIsCountedOnce(t *testing.T) {
	chatGateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, _ := quietDelivery(chatGateway)
	ctx, stop := context.WithCancel(t.Context())
	driver.liveUntil(ctx)
	driver.deliverNotice(ctx, noticeDelivery{sink: refusingNoticeSink{}, lang: inFrench, room: roomAt(0, chatGateway), notice: accountNotice(), released: true})
	stop()
	driver.Stop(t.Context())

	if total := sumLossCounts(chatGateway); total != 1 {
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
		chatGateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
		driver, _ := quietDelivery(chatGateway)
		sink := &countingNoticeSink{}
		const queued = 8
		for range queued {
			if ok, _ := driver.queueNotice(noticeDelivery{sink: sink, lang: inFrench, room: roomAt(0, chatGateway), notice: accountNotice(), released: true}); !ok {
				t.Fatal("the notice was not queued before the stop")
			}
		}
		ctx, stop := context.WithCancel(t.Context())
		stop()
		driver.deliverNotices(ctx)
		driver.Stop(t.Context())

		if calls := sink.calls.Load(); calls != 0 {
			t.Fatalf("%d notices queued at the stop were sent, want none", calls)
		}
		if total := sumLossCounts(chatGateway); total != queued {
			t.Fatalf("%d notices queued at the stop were told lost, want exactly %d", total, queued)
		}
	}
}

func TestSetHeldLifetimeTwiceDoesNotPanic(t *testing.T) {
	chatGateway := &emittingNoticeGateway{noticeGateway: newNoticeGateway()}
	driver, _ := quietDelivery(chatGateway)
	ctx, stop := context.WithCancel(t.Context())
	driver.liveUntil(ctx)
	driver.liveUntil(ctx)
	stop()
	select {
	case <-driver.done:
	case <-time.After(5 * time.Second):
		t.Fatal("the held lifetime did not end with its context")
	}
}
