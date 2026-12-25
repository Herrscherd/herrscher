package host

import (
	"context"
	"strconv"
	"testing"
	"time"
)

func mustStartLink(ctx context.Context, t *testing.T, d *sessionDriver) {
	t.Helper()
	if err := d.link.Start(ctx); err != nil {
		t.Fatal(err)
	}
}

func awaitTurnFrames(t *testing.T, d *sessionDriver, count int, suffix string) {
	t.Helper()
	deadline := time.After(2 * time.Second)
	for want := range count {
		select {
		case frame := <-d.link.Frames():
			if frame.Text != strconv.Itoa(want) {
				t.Fatalf("turn frame %d = %q, want %d: frames reordered", want, frame.Text, want)
			}
		case <-deadline:
			t.Fatalf("only %d of %d turn frames reached the inbox%s", want, count, suffix)
		}
	}
}
