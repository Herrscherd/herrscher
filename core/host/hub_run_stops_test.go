package host

import (
	"slices"
	"testing"
	"time"
)

func TestAwaitStopsWithinNamesWhatDidNotFinish(t *testing.T) {
	finished := make(chan struct{})
	close(finished)
	stuck := make(chan struct{})
	result := make(chan []string, 1)
	go func() {
		result <- awaitStopsWithin(50*time.Millisecond, namedStop{name: "finished watcher", done: finished}, namedStop{name: "stuck watcher", done: stuck})
	}()
	select {
	case got := <-result:
		if !slices.Equal(got, []string{"stuck watcher"}) {
			t.Fatalf("unfinished tasks %v, want only the stuck watcher", got)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the bounded wait never returned with a stuck task")
	}
}

func TestAwaitStopsWithinReturnsNothingWhenEveryTaskFinished(t *testing.T) {
	first := make(chan struct{})
	close(first)
	second := make(chan struct{})
	close(second)
	if got := awaitStopsWithin(time.Hour, namedStop{name: "first", done: first}, namedStop{name: "second", done: second}); len(got) != 0 {
		t.Fatalf("unfinished tasks %v after every task finished", got)
	}
}
