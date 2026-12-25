package inflight_test

import (
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/inflight"
)

const (
	budget = 2 * time.Second
	grace  = 3 * time.Second
)

func elapsedIn(wait func()) time.Duration {
	started := time.Now()
	wait()
	return time.Since(started)
}

func silent(time.Duration) {}

func TestAGroupSettlesWhenItsLastWorkEndsHoweverOftenItIsEnded(t *testing.T) {
	var group inflight.Group
	first, second := group.Begin(), group.Begin()
	settled := group.Settled()
	first()
	first()
	if group.Pending() != 1 {
		t.Fatalf("pending = %d, want the second work only", group.Pending())
	}
	select {
	case <-settled:
		t.Fatal("the group settled while a work is under way")
	default:
	}
	second()
	<-settled
	<-group.Settled()
}

func TestAWindowSharesItsBudgetAndLeavesALateWaitTheRestOfItsGrace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		window, cancel := inflight.NewWindow(budget, grace)
		defer cancel()
		stuck := make(chan struct{})
		if waited := elapsedIn(func() {
			if window.Finished(stuck) {
				t.Error("a stuck work was reported as finished")
			}
		}); waited != budget {
			t.Fatalf("the first wait took %v, want the budget %v", waited, budget)
		}
		if waited := elapsedIn(func() { window.Finished(stuck) }); waited != grace-budget {
			t.Fatalf("the late wait took %v, want what is left of the grace, %v", waited, grace-budget)
		}
	})
}

func TestAWindowStopsAtTheFirstGroupThatDoesNotSettle(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		window, cancel := inflight.NewWindow(budget, grace)
		defer cancel()
		var idle, stuck, other inflight.Group
		defer stuck.Begin()()
		defer other.Begin()()
		if waited := elapsedIn(func() {
			if window.Settled(&idle, &stuck, &other) {
				t.Error("a stuck group was reported as settled")
			}
		}); waited != budget {
			t.Fatalf("the wait took %v, want the budget spent once, %v", waited, budget)
		}
		if !window.Settled(&idle) {
			t.Fatal("an idle group was not settled once the budget is spent")
		}
	})
}

func TestTheGraceOfTheWritesIsSpentOnceAndItsOverrunToldOnce(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var told []time.Duration
		writes := inflight.NewWrites(grace, func(spent time.Duration) { told = append(told, spent) })
		end := writes.Begin()
		waited := elapsedIn(func() {
			for range 2 {
				if writes.Await() {
					t.Error("a stuck write was reported as ended")
				}
			}
		})
		end()
		if waited != grace {
			t.Fatalf("two waits took %v, want one grace %v", waited, grace)
		}
		if !writes.Await() {
			t.Fatal("the writes had all ended")
		}
		if len(told) != 1 || told[0] != grace {
			t.Fatalf("overruns told = %v, want one of %v", told, grace)
		}
	})
}

func TestAWriteThatBeginsAfterTheStopIsToldOnceAndStillCounted(t *testing.T) {
	told := 0
	writes := inflight.NewWrites(grace, func(time.Duration) { told++ })
	if !writes.Await() || told != 0 {
		t.Fatalf("no write is under way, yet %d overruns were told", told)
	}
	writes.Stop()
	writes.Stop()
	first := writes.Begin()
	second := writes.Child().Begin()
	if told != 1 || writes.Pending() != 2 {
		t.Fatalf("overruns told = %d, pending = %d, want 1 and 2", told, writes.Pending())
	}
	first()
	second()
	if writes.Pending() != 0 {
		t.Fatalf("pending = %d once the late writes ended, want 0", writes.Pending())
	}
}

func TestAChildWaitsForItsOwnWritesAndItsParentForBoth(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		parent := inflight.NewWrites(grace, silent)
		endParent := parent.Begin()
		child := parent.Child()
		if waited := elapsedIn(func() { child.Await() }); waited != 0 {
			t.Fatalf("the child waited %v for a write of its parent, want none", waited)
		}
		endChild := child.Begin()
		if parent.Pending() != 2 || child.Pending() != 1 {
			t.Fatalf("pending = %d for the parent and %d for the child, want 2 and 1", parent.Pending(), child.Pending())
		}
		endChild()
		endParent()
		if !parent.Await() || child.Grace() != grace {
			t.Fatalf("the parent is still waiting, or the child grace is %v, want %v", child.Grace(), grace)
		}
	})
}
