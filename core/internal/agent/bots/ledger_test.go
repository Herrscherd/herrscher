package bots

import (
	"errors"
	"path/filepath"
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
	mustAdmit(t, ledger, rule, "a")
	mustAdmit(t, ledger, rule, "b")
	if err := ledger.Admit(rule, "c"); !errors.Is(err, contracts.ErrStaySilent) {
		t.Fatalf("third in a minute: err = %v", err)
	}
	clock.now = clock.now.Add(time.Minute + time.Second)
	mustAdmit(t, ledger, rule, "c")
}

func TestHourlyLimitCountsOnePersonAtATime(t *testing.T) {
	ledger, _ := newTestLedger(t)
	rule := Rule{Active: true, Hourly: 1}
	mustAdmit(t, ledger, rule, "a")
	if err := ledger.Admit(rule, "a"); !errors.Is(err, contracts.ErrStaySilent) {
		t.Fatalf("second from a: err = %v", err)
	}
	mustAdmit(t, ledger, rule, "b")
}

func TestARefusedMessageIsNotCounted(t *testing.T) {
	ledger, _ := newTestLedger(t)
	rule := Rule{Active: true, Hourly: 1}
	mustAdmit(t, ledger, rule, "a")
	_ = ledger.Admit(rule, "a")
	count, err := ledger.Count()
	if err != nil || count != 1 {
		t.Fatalf("count = %d, %v", count, err)
	}
}

func TestNoLimitAdmitsEverything(t *testing.T) {
	ledger, _ := newTestLedger(t)
	rule := Rule{Active: true}
	for range 20 {
		mustAdmit(t, ledger, rule, "a")
	}
}

func TestCountForgetsMessagesOlderThanAWeek(t *testing.T) {
	ledger, clock := newTestLedger(t)
	rule := Rule{Active: true}
	mustAdmit(t, ledger, rule, "a")
	clock.now = clock.now.Add(ledgerRetention + time.Hour)
	mustAdmit(t, ledger, rule, "b")
	count, err := ledger.Count()
	if err != nil || count != 1 {
		t.Fatalf("count = %d, %v", count, err)
	}
}

func mustAdmit(t *testing.T, ledger *Ledger, rule Rule, person string) {
	t.Helper()
	if err := ledger.Admit(rule, person); err != nil {
		t.Fatalf("admit %s: %v", person, err)
	}
}
