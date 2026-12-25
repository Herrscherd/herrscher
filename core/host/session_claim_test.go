package host

import (
	"context"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
)

func TestClaimIdleRefusesASessionWithATurnOrAQueuedMessage(t *testing.T) {
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	driver := testDriver(driverNeeds{name: "s1"})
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

	mustPush(t, driver.backlog, backlog.Item{})
	if _, ok := sessions.claimIdle("s1"); ok {
		t.Fatal("a session with a queued message must not be claimable")
	}
	mustTake(t, driver.backlog)

	if _, ok := sessions.claimIdle("absente"); !ok {
		t.Fatal("a session without a running driver has nothing to race with")
	}
}

func TestPumpExitsOnTeardownWhileAClaimIsHeld(t *testing.T) {
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	driver := testDriver(driverNeeds{name: "s1"})
	sessions.register("s1", driver)
	release, ok := sessions.claimIdle("s1")
	if !ok {
		t.Fatal("an idle session must be claimable")
	}
	defer release()
	pumpCtx, stop := context.WithCancel(t.Context())
	done := make(chan struct{})
	mustPush(t, driver.backlog, backlog.Item{})
	go func() {
		driver.engine.Run(pumpCtx)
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
	driver := testDriver(driverNeeds{name: "s1"})
	if driver.engine.Working() {
		t.Fatal("an idle driver must not report a turn")
	}
	if !driver.enterTurn(t.Context()) {
		t.Fatal("entering a turn on an idle driver must succeed")
	}
	if !driver.engine.Working() {
		t.Fatal("a driver holding its turn token must report a turn")
	}
	driver.releaseTurn()
	if driver.engine.Working() {
		t.Fatal("a released turn token must not report a turn")
	}
}

func TestAClaimedSessionIsRefusedButNotWorking(t *testing.T) {
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	driver := testDriver(driverNeeds{name: "s1"})
	sessions.register("s1", driver)
	release, ok := sessions.claimIdle("s1")
	if !ok {
		t.Fatal("an idle session must be claimable")
	}
	if driver.engine.Working() {
		t.Fatal("a rewind or undo claim must not show the session as working")
	}
	if _, again := sessions.claimIdle("s1"); again {
		t.Fatal("a claimed session must stay exclusive")
	}
	release()
	if driver.engine.Working() {
		t.Fatal("releasing a claim must leave the session idle")
	}
	if _, ok := sessions.claimIdle("s1"); !ok {
		t.Fatal("a released claim must free the session")
	}
}

func TestClaimTurnSlotHoldsTheSlotAndKeepsTheQueue(t *testing.T) {
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	driver := testDriver(driverNeeds{name: "s1"})
	sessions.register("s1", driver)
	mustPush(t, driver.backlog, backlog.Item{})

	release, ok := sessions.claimTurnSlot("s1")
	if !ok {
		t.Fatal("a queued message must not block the turn slot: the message waits in the queue")
	}
	if _, again := sessions.claimTurnSlot("s1"); again {
		t.Fatal("a held turn slot must refuse a second claim")
	}
	release()
	if driver.backlog.Len() != 1 {
		t.Fatalf("the queued message must survive the claim: pending = %d", driver.backlog.Len())
	}
	mustTake(t, driver.backlog)
}

func TestMessagesReceivedDuringAClaimAreTakenOnceAndInOrderAfterIt(t *testing.T) {
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	driver := testDriver(driverNeeds{name: "s1"})
	sessions.register("s1", driver)

	release, ok := sessions.claimTurnSlot("s1")
	if !ok {
		t.Fatal("the turn slot must be claimed")
	}
	mustPush(t, driver.backlog, backlog.Item{Event: contracts.Event{Value: "1"}})
	mustPush(t, driver.backlog, backlog.Item{Event: contracts.Event{Value: "2"}})
	release()

	if first := mustTake(t, driver.backlog); first.Event.Value != "1" {
		t.Fatalf("first taken message = %q, want the first one received", first.Event.Value)
	}
	if second := mustTake(t, driver.backlog); second.Event.Value != "2" {
		t.Fatalf("second taken message = %q, want the second one received", second.Event.Value)
	}
	if _, more := driver.backlog.Next(); more {
		t.Fatal("each message must be taken once")
	}
}

func TestRetireKeepsTheStoppingDriverClaimedUntilItsLateTurnEnds(t *testing.T) {
	sessions := newSessionTable(clitext.NewMessages(), nil, nil)
	oldRun := testDriver(driverNeeds{name: "s1"})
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

	newRun := testDriver(driverNeeds{name: "s1"})
	sessions.register("s1", newRun)
	sessions.retire("s1", oldRun, stop, done)
	if sessions.lookup("s1") != newRun {
		t.Fatal("retiring an old driver must not remove the driver that replaced it")
	}
	if _, ok := sessions.claimTurnSlot("s1"); !ok {
		t.Fatal("the replacing driver must be claimable once the old run has ended")
	}
}
