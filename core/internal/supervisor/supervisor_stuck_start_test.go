package supervisor

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

func TestStartWithinReturnsStillStoppingAfterTheGrace(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		grace := time.Second
		release := make(chan struct{})
		defer close(release)
		started := make(chan struct{})
		var runs atomic.Int32
		s := New(context.Background(), Needs{Bin: "/bin/herrscher", Layout: testLayout(t)})
		s.run = func(ctx context.Context, _ Session) {
			if runs.Add(1) > 1 {
				return
			}
			close(started)
			<-ctx.Done()
			<-release
		}

		s.Start(Session{Name: "demo"})
		<-started
		stopped := make(chan error, 1)
		go func() { stopped <- s.Stop("demo") }()
		synctest.Wait()

		result := make(chan error, 1)
		go func() { result <- s.StartWithin(Session{Name: "demo"}, grace) }()
		select {
		case err := <-result:
			if !errors.Is(err, ErrStillStopping) {
				t.Fatalf("StartWithin = %v, want ErrStillStopping", err)
			}
		case <-time.After(2 * grace):
			t.Fatal("StartWithin kept waiting for a stuck loop past the grace")
		}
		if got := runs.Load(); got != 1 {
			t.Fatalf("a refused start launched a replacement run: %d runs", got)
		}
	})
}
