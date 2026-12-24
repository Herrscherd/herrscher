package reviewloop

import (
	"testing"
	"time"
)

func TestKeyedLocksDropIdleKeys(t *testing.T) {
	var locks keyedLocks
	for i := range 100 {
		locks.lock(observationKey("main", i))()
	}
	if len(locks.locks) != 0 {
		t.Fatalf("idle keys kept in the table: %d", len(locks.locks))
	}
	unlock := locks.lock(observationKey("main", 1))
	if len(locks.locks) != 1 {
		t.Fatalf("held key missing from the table: %d", len(locks.locks))
	}
	unlock()
	if len(locks.locks) != 0 {
		t.Fatalf("released key kept in the table: %d", len(locks.locks))
	}
}

func TestKeyedLocksHeldPairDoesNotBlockOtherPairs(t *testing.T) {
	var locks keyedLocks
	unlockFirst := locks.lock(observationKey("main", 1))
	defer unlockFirst()

	acquired := make(chan func(), 2)
	go func() {
		acquired <- locks.lock(observationKey("main", 2))
	}()
	go func() {
		acquired <- locks.lock(observationKey("other", 1))
	}()
	deadline := time.After(2 * time.Second)
	for range 2 {
		select {
		case unlock := <-acquired:
			unlock()
		case <-deadline:
			t.Fatal("a held pair blocks another pair")
		}
	}
}
