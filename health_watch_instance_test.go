package main

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

var errWatchSeenEnough = errors.New("watch seen enough")

func TestHealthWatchPicksUpTheInstanceIDTheDaemonRecordsAfterTheWatchStarted(t *testing.T) {
	statePath := filepath.Join(t.TempDir(), "state.json")
	ticks := make(chan time.Time)
	var seen []string
	firstChecked := make(chan struct{})
	check := func(served servedInstance) error {
		seen = append(seen, served.id)
		switch len(seen) {
		case 1:
			close(firstChecked)
		case 2:
			return errWatchSeenEnough
		}
		return nil
	}
	done := make(chan error, 1)
	go func() { done <- watchServedInstance(t.Context(), statePath, ticks, check) }()
	<-firstChecked
	state := []byte(`{"format": 1, "instanceID": "work", "home": {"id": "h", "type": "category"}, "sessions": []}`)
	if err := os.WriteFile(statePath, state, 0o600); err != nil {
		t.Fatal(err)
	}
	ticks <- time.Now()
	if err := <-done; !errors.Is(err, errWatchSeenEnough) {
		t.Fatalf("watch ended with %v, want it stopped by the second check", err)
	}
	if len(seen) != 2 || seen[0] != "" || seen[1] != "work" {
		t.Fatalf("instances checked = %q, want none before the daemon recorded its id and work after", seen)
	}
}
