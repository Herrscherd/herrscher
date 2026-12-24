package sessionforge

import (
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

type stoppedClock struct {
	now time.Time
}

func (c *stoppedClock) Now() time.Time { return c.now }

func (*stoppedClock) After(time.Duration) <-chan time.Time { return nil }

func TestSightingsOfVanishedSessionsAreDropped(t *testing.T) {
	clock := &stoppedClock{now: time.Unix(0, 0)}
	seen := newSightings(clock)
	seen.remember("kept", contracts.PullRequest{}, clock.now)
	clock.now = clock.now.Add(29 * time.Second)
	seen.remember("other", contracts.PullRequest{}, clock.now)
	if n := len(seen.byName); n != 2 {
		t.Fatalf("sightings kept %d sessions 29 s after the first, want 2", n)
	}
	clock.now = clock.now.Add(2 * time.Second)
	seen.remember("third", contracts.PullRequest{}, clock.now)
	if _, ok := seen.byName["kept"]; ok {
		t.Fatal("a sighting 31 s old was kept")
	}
	if n := len(seen.byName); n != 2 {
		t.Fatalf("sightings kept %d sessions, want the two seen within the window", n)
	}
}

func TestSightingExactlyAtTheWindowEdgeSurvivesAPurge(t *testing.T) {
	clock := &stoppedClock{now: time.Unix(0, 0)}
	seen := newSightings(clock)
	seen.remember("edge", contracts.PullRequest{}, clock.now)
	clock.now = clock.now.Add(sightingAge)
	seen.remember("other", contracts.PullRequest{}, clock.now)
	if _, ok := seen.byName["edge"]; !ok {
		t.Fatal("a sighting exactly 30 s old was purged, want it kept at the window edge")
	}
}
