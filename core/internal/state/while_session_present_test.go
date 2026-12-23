package state

import (
	"path/filepath"
	"sync"
	"testing"
	"time"
)

func TestWhileSessionPresentHoldsTheLockAgainstARemoval(t *testing.T) {
	store := NewState(filepath.Join(t.TempDir(), "state.json"))
	if err := store.AddSessionInSlot(Session{Name: "s1", Worktree: "/wt/s1"}, nil); err != nil {
		t.Fatal(err)
	}
	sess, found := store.FindSession("s1")
	if !found {
		t.Fatal("s1 is not in memory after it was added")
	}
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	releaseCritical := func() { once.Do(func() { close(release) }) }
	defer releaseCritical()
	held := make(chan bool, 1)
	go func() {
		held <- store.WhileSessionPresent(sess.Incarnation, func(string) {
			close(entered)
			<-release
		})
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the critical section never started")
	}
	removed := make(chan error, 1)
	go func() { _, err := store.RemoveSession("s1"); removed <- err }()
	select {
	case err := <-removed:
		t.Fatalf("RemoveSession returned while the critical section still held the session: %v", err)
	case <-time.After(200 * time.Millisecond):
	}
	releaseCritical()
	select {
	case ok := <-held:
		if !ok {
			t.Fatal("the critical section reported the session absent while it was present")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the critical section did not return after its release")
	}
	select {
	case err := <-removed:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("RemoveSession did not return after the critical section was released")
	}
	if _, stillThere := store.FindSession("s1"); stillThere {
		t.Fatal("s1 is still in memory after its removal")
	}
}
