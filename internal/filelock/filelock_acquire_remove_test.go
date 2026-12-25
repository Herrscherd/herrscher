package filelock

import (
	"context"
	"errors"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func removableRoot(t *testing.T) *os.Root {
	t.Helper()
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := root.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	release, err := AcquireAndRemoveIn(context.Background(), root, "probe.lock")
	if errors.Is(err, ErrUnsupportedPlatform) {
		t.Skip("this platform has no file lock")
	}
	if err != nil {
		t.Fatal(err)
	}
	release()
	return root
}

func TestAcquireAndRemoveInNeverLetsTwoHoldersIn(t *testing.T) {
	root := removableRoot(t)
	var inside, overlaps atomic.Int32
	var wg sync.WaitGroup
	for range 8 {
		wg.Go(func() {
			for range 20 {
				release, err := AcquireAndRemoveIn(context.Background(), root, "gate.lock")
				if err != nil {
					t.Error(err)
					return
				}
				if inside.Add(1) > 1 {
					overlaps.Add(1)
				}
				time.Sleep(time.Millisecond)
				inside.Add(-1)
				release()
			}
		})
	}
	wg.Wait()
	if n := overlaps.Load(); n != 0 {
		t.Fatalf("%d acquisitions overlapped: two holders of the same lock at once", n)
	}
}

func TestAcquireAndRemoveInWaitsForTheReleaseThenTakesTheLock(t *testing.T) {
	root := removableRoot(t)
	release, err := AcquireAndRemoveIn(context.Background(), root, "gate.lock")
	if err != nil {
		t.Fatal(err)
	}
	acquired := make(chan func(), 1)
	go func() {
		next, err := AcquireAndRemoveIn(context.Background(), root, "gate.lock")
		if err != nil {
			t.Error(err)
			return
		}
		acquired <- next
	}()
	select {
	case <-acquired:
		t.Fatal("the waiter took the lock while it was held")
	case <-time.After(50 * time.Millisecond):
	}
	release()
	select {
	case next := <-acquired:
		next()
	case <-time.After(5 * time.Second):
		t.Fatal("the waiter never took the lock after the release")
	}
}

func TestAcquireAndRemoveInStopsWhenItsContextEnds(t *testing.T) {
	root := removableRoot(t)
	release, err := AcquireAndRemoveIn(context.Background(), root, "gate.lock")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	if _, err := AcquireAndRemoveIn(ctx, root, "gate.lock"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want the context's deadline", err)
	}
}
