package host

import (
	"context"
	"io"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestClaimIdleRefusesASessionWithATurnOrAQueuedMessage(t *testing.T) {
	sessions := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	driver := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "s1", nil, nil, nil, io.Discard)
	sessions.register("s1", driver)

	release, ok := sessions.claimIdle("s1")
	if !ok {
		t.Fatal("an idle session must be claimable")
	}
	if _, again := sessions.claimIdle("s1"); again {
		t.Fatal("a claimed session must refuse a second claim")
	}
	release()

	if !driver.enterTurn(t.Context()) {
		t.Fatal("entering a turn on an idle session must succeed")
	}
	if _, ok := sessions.claimIdle("s1"); ok {
		t.Fatal("a session with a turn in flight must not be claimable")
	}
	driver.releaseTurn()

	mustPush(t, driver.queue, queued{})
	if _, ok := sessions.claimIdle("s1"); ok {
		t.Fatal("a session with a queued message must not be claimable")
	}
	mustTake(t, driver.queue)

	if _, ok := sessions.claimIdle("absente"); !ok {
		t.Fatal("a session without a running driver has nothing to race with")
	}
}

func TestPumpExitsOnTeardownWhileAClaimIsHeld(t *testing.T) {
	sessions := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	driver := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "s1", nil, nil, nil, io.Discard)
	sessions.register("s1", driver)
	release, ok := sessions.claimIdle("s1")
	if !ok {
		t.Fatal("an idle session must be claimable")
	}
	defer release()
	pumpCtx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	mustPush(t, driver.queue, queued{})
	go func() {
		driver.pump(pumpCtx)
		close(done)
	}()
	stop()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("a pump blocked by a rewind claim must still exit on teardown")
	}
}

func TestInTurnFollowsTheTurnToken(t *testing.T) {
	driver := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "s1", nil, nil, nil, io.Discard)
	if driver.inTurn() {
		t.Fatal("an idle driver must not report a turn")
	}
	if !driver.enterTurn(t.Context()) {
		t.Fatal("entering a turn on an idle driver must succeed")
	}
	if !driver.inTurn() {
		t.Fatal("a driver holding its turn token must report a turn")
	}
	driver.releaseTurn()
	if driver.inTurn() {
		t.Fatal("a released turn token must not report a turn")
	}
}

func TestAClaimedSessionIsRefusedButNotWorking(t *testing.T) {
	sessions := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	driver := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "s1", nil, nil, nil, io.Discard)
	sessions.register("s1", driver)
	release, ok := sessions.claimIdle("s1")
	if !ok {
		t.Fatal("an idle session must be claimable")
	}
	if driver.inTurn() {
		t.Fatal("a rewind or undo claim must not show the session as working")
	}
	if _, again := sessions.claimIdle("s1"); again {
		t.Fatal("a claimed session must stay exclusive")
	}
	release()
	if driver.inTurn() {
		t.Fatal("releasing a claim must leave the session idle")
	}
	if _, ok := sessions.claimIdle("s1"); !ok {
		t.Fatal("a released claim must free the session")
	}
}

func TestClaimTurnSlotHoldsTheSlotAndKeepsTheQueue(t *testing.T) {
	sessions := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	driver := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "s1", nil, nil, nil, io.Discard)
	sessions.register("s1", driver)
	mustPush(t, driver.queue, queued{})

	release, ok := sessions.claimTurnSlot("s1")
	if !ok {
		t.Fatal("a queued message must not block the turn slot: the message waits in the queue")
	}
	if _, again := sessions.claimTurnSlot("s1"); again {
		t.Fatal("a held turn slot must refuse a second claim")
	}
	release()
	if driver.queue.pending() != 1 {
		t.Fatalf("the queued message must survive the claim: pending = %d", driver.queue.pending())
	}
	mustTake(t, driver.queue)
}

func TestMessagesReceivedDuringAClaimAreTakenOnceAndInOrderAfterIt(t *testing.T) {
	sessions := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	driver := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "s1", nil, nil, nil, io.Discard)
	sessions.register("s1", driver)

	release, ok := sessions.claimTurnSlot("s1")
	if !ok {
		t.Fatal("the turn slot must be claimed")
	}
	mustPush(t, driver.queue, queued{interrupts: 1})
	mustPush(t, driver.queue, queued{interrupts: 2})
	release()

	if first := mustTake(t, driver.queue); first.interrupts != 1 {
		t.Fatalf("first taken message = %d, want the first one received", first.interrupts)
	}
	if second := mustTake(t, driver.queue); second.interrupts != 2 {
		t.Fatalf("second taken message = %d, want the second one received", second.interrupts)
	}
	if _, more := driver.queue.take(); more {
		t.Fatal("each message must be taken once")
	}
}

func TestRetireKeepsTheStoppingDriverClaimedUntilItsLateTurnEnds(t *testing.T) {
	sessions := newSessionTable(clitext.NewMessages(), clitext.NewMessages(), nil, nil)
	oldRun := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "s1", nil, nil, nil, io.Discard)
	sessions.register("s1", oldRun)
	if !oldRun.enterTurn(t.Context()) {
		t.Fatal("entering the late turn of the old run must succeed")
	}

	stopCtx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	retired := make(chan struct{})
	go func() {
		sessions.retire("s1", oldRun, stop, done)
		close(retired)
	}()
	select {
	case <-stopCtx.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("retire must stop the driver")
	}

	if sessions.lookup("s1") != oldRun {
		t.Fatal("a stopping driver must stay registered until its run ends, so a claim sees it")
	}
	if _, ok := sessions.claimTurnSlot("s1"); ok {
		t.Fatal("a claim must be refused while the late turn of the old run is in flight")
	}
	oldRun.releaseTurn()
	select {
	case <-retired:
		t.Fatal("retire must not return before the old run has ended")
	default:
	}
	close(done)
	<-retired
	if sessions.lookup("s1") != nil {
		t.Fatal("a retired driver must leave the table")
	}

	newRun := newSessionDriver(clitext.NewMessages(), clitext.NewMessages(), "s1", nil, nil, nil, io.Discard)
	sessions.register("s1", newRun)
	sessions.retire("s1", oldRun, stop, done)
	if sessions.lookup("s1") != newRun {
		t.Fatal("retiring an old driver must not remove the driver that replaced it")
	}
	if _, ok := sessions.claimTurnSlot("s1"); !ok {
		t.Fatal("the replacing driver must be claimable once the old run has ended")
	}
}
