package compaction

import (
	"errors"
	"testing"
	"testing/synctest"
)

type requestOutcome struct {
	joined bool
	err    error
}

func TestARequestJoinsTheOneThatWaits(t *testing.T) {
	tests := []struct {
		name        string
		first       string
		second      string
		instruction string
	}{
		{name: "the last instruction wins", first: "one", second: "two", instruction: "two"},
		{name: "no instruction keeps the first", first: "one", instruction: "one"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			fixture := newRunnerFixture(t, settingsOf(80), &fakeBridge{})
			if joined, err := fixture.Request(tc.first, func() bool { return true }); joined || err != nil {
				t.Fatalf("first request = %t, %v, want a new one", joined, err)
			}
			joined, err := fixture.Request(tc.second, func() bool {
				t.Error("a request that joins another was queued")
				return true
			})
			if !joined || err != nil {
				t.Fatalf("second request = %t, %v, want it to join the first", joined, err)
			}
			fixture.Manual(t.Context())
			if got := fixture.bridge.requests[0].Instruction; got != tc.instruction {
				t.Fatalf("instruction = %q, want %q", got, tc.instruction)
			}
		})
	}
}

func TestARequestThatJoinedIsRefusedWithTheOneItJoined(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fixture := newRunnerFixture(t, settingsOf(80), &fakeBridge{})
		room := make(chan bool)
		first := make(chan requestOutcome, 1)
		second := make(chan requestOutcome, 1)
		go func() {
			joined, err := fixture.Request("one", func() bool { return <-room })
			first <- requestOutcome{joined: joined, err: err}
		}()
		synctest.Wait()
		go func() {
			joined, err := fixture.Request("two", func() bool { return true })
			second <- requestOutcome{joined: joined, err: err}
		}()
		synctest.Wait()
		room <- false
		if got := <-first; got.joined || !errors.Is(got.err, ErrQueueFull) {
			t.Fatalf("first request = %+v, want ErrQueueFull", got)
		}
		if got := <-second; !got.joined || !errors.Is(got.err, ErrQueueFull) {
			t.Fatalf("second request = %+v, want the refusal of the first", got)
		}
		if joined, err := fixture.Request("three", func() bool { return true }); joined || err != nil {
			t.Fatalf("next request = %t, %v, want a new one", joined, err)
		}
	})
}
