package bots

import (
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

type fakeClock struct{ now time.Time }

func (c *fakeClock) read() time.Time { return c.now }

func newTestLedger(t *testing.T) (*Ledger, *fakeClock) {
	t.Helper()
	clock := &fakeClock{now: time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)}
	return NewLedger(filepath.Join(t.TempDir(), "ledger.json"), clock.read), clock
}

func TestPerMinuteLimitCountsEveryPersonAndResetsAfterAMinute(t *testing.T) {
	ledger, clock := newTestLedger(t)
	rule := Rule{Active: true, PerMinute: 2}
	mustReserve(t, ledger, rule, "a")
	mustReserve(t, ledger, rule, "b")
	if _, err := ledger.Reserve(rule, "c"); !errors.Is(err, contracts.ErrStaySilent) {
		t.Fatalf("third in a minute: err = %v", err)
	}
	clock.now = clock.now.Add(time.Minute + time.Second)
	mustReserve(t, ledger, rule, "c")
}

func TestHourlyLimitCountsOnePersonAtATime(t *testing.T) {
	ledger, _ := newTestLedger(t)
	rule := Rule{Active: true, Hourly: 1}
	mustReserve(t, ledger, rule, "a")
	if _, err := ledger.Reserve(rule, "a"); !errors.Is(err, contracts.ErrStaySilent) {
		t.Fatalf("second from a: err = %v", err)
	}
	mustReserve(t, ledger, rule, "b")
}

func TestARefusedMessageIsNotCounted(t *testing.T) {
	ledger, _ := newTestLedger(t)
	rule := Rule{Active: true, Hourly: 1}
	mustReserve(t, ledger, rule, "a")
	if _, err := ledger.Reserve(rule, "a"); !errors.Is(err, contracts.ErrStaySilent) {
		t.Fatalf("refused: err = %v", err)
	}
	count, err := ledger.Count()
	if err != nil || count != 1 {
		t.Fatalf("count = %d, %v", count, err)
	}
}

func TestReleaseGivesTheCountBack(t *testing.T) {
	ledger, _ := newTestLedger(t)
	rule := Rule{Active: true, PerMinute: 1}
	reservation := mustReserve(t, ledger, rule, "a")
	if _, err := ledger.Reserve(rule, "b"); !errors.Is(err, contracts.ErrStaySilent) {
		t.Fatalf("reserved place taken: err = %v", err)
	}
	if err := reservation.Release(); err != nil {
		t.Fatalf("release: %v", err)
	}
	mustReserve(t, ledger, rule, "b")
	count, err := ledger.Count()
	if err != nil || count != 1 {
		t.Fatalf("count after release = %d, %v", count, err)
	}
}

func TestSimultaneousMessagesCannotBothPassTheLimit(t *testing.T) {
	ledger, _ := newTestLedger(t)
	rule := Rule{Active: true, PerMinute: 1}
	var wg sync.WaitGroup
	admitted := make(chan error, 2)
	for _, person := range []string{"a", "b"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := ledger.Reserve(rule, person)
			admitted <- err
		}()
	}
	wg.Wait()
	close(admitted)
	passed := 0
	for err := range admitted {
		if err == nil {
			passed++
		}
	}
	if passed != 1 {
		t.Fatalf("messages let through = %d, want 1", passed)
	}
}

func TestNoLimitAdmitsEverything(t *testing.T) {
	ledger, _ := newTestLedger(t)
	rule := Rule{Active: true}
	for range 20 {
		mustReserve(t, ledger, rule, "a")
	}
}

func TestCountForgetsMessagesOlderThanAWeek(t *testing.T) {
	ledger, clock := newTestLedger(t)
	rule := Rule{Active: true}
	mustReserve(t, ledger, rule, "a")
	clock.now = clock.now.Add(ledgerRetention + time.Hour)
	mustReserve(t, ledger, rule, "b")
	count, err := ledger.Count()
	if err != nil || count != 1 {
		t.Fatalf("count = %d, %v", count, err)
	}
}

func mustReserve(t *testing.T, ledger *Ledger, rule Rule, person string) Reservation {
	t.Helper()
	reservation, err := ledger.Reserve(rule, person)
	if err != nil {
		t.Fatalf("reserve %s: %v", person, err)
	}
	return reservation
}
