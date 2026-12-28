package supervisor

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"
)

func TestStopWithinReturnsStillStoppingAfterTheGrace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		grace := time.Second
		release := make(chan struct{})
		defer close(release)
		started := make(chan struct{})
		s := New(context.Background(), Needs{Bin: "/bin/herrscher", Layout: testLayout(t)})
		s.run = func(ctx context.Context, _ Session) {
			close(started)
			<-ctx.Done()
			<-release
		}

		s.Start(Session{Name: "demo"})
		<-started

		result := make(chan error, 1)
		go func() { result <- s.StopWithin("demo", grace) }()
		select {
		case err := <-result:
			if !errors.Is(err, ErrStillStopping) {
				t.Fatalf("StopWithin = %v, want ErrStillStopping", err)
			}
		case <-time.After(2 * grace):
			t.Fatal("StopWithin kept waiting for a stuck loop past the grace")
		}
	})
}
