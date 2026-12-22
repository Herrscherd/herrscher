package host

import (
	"context"
	"io"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestClaimIdleRefusesASessionWithATurnOrAQueuedMessage(t *testing.T) {
	sessions := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	driver := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", nil, nil, nil, io.Discard)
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
	sessions := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	driver := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", nil, nil, nil, io.Discard)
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
	driver := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", nil, nil, nil, io.Discard)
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
	sessions := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	driver := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", nil, nil, nil, io.Discard)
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
	sessions := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	driver := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", nil, nil, nil, io.Discard)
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
	sessions := newSessionTable(newHostMessages(), clitext.NewMessages(), nil, nil)
	driver := newSessionDriver(newHostMessages(), clitext.NewMessages(), "s1", nil, nil, nil, io.Discard)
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
