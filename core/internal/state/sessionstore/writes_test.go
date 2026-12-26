package sessionstore

import (
	"errors"
	"slices"
	"testing"
)

type recordingTracker struct {
	events []string
}

func (r *recordingTracker) Begin() func() {
	r.events = append(r.events, "begin")
	return func() { r.events = append(r.events, "end") }
}

func TestARecordBracketsTheWriteWithBeginAndEnd(t *testing.T) {
	tracker := &recordingTracker{}
	records := Records{Writes: tracker}

	err := records.write(func() error {
		tracker.events = append(tracker.events, "write")
		return nil
	})
	if err != nil {
		t.Fatalf("write returned %v, want nil", err)
	}
	want := []string{"begin", "write", "end"}
	if !slices.Equal(tracker.events, want) {
		t.Fatalf("events = %v, want %v", tracker.events, want)
	}
}

func TestARecordReturnsTheWriteErrorAndStillEnds(t *testing.T) {
	tracker := &recordingTracker{}
	records := Records{Writes: tracker}
	boom := errors.New("disk full")

	err := records.write(func() error { return boom })

	if !errors.Is(err, boom) {
		t.Fatalf("write returned %v, want %v", err, boom)
	}
	want := []string{"begin", "end"}
	if !slices.Equal(tracker.events, want) {
		t.Fatalf("events = %v, want %v", tracker.events, want)
	}
}
