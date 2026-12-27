package pulse_test

import (
	"context"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/pulse"
)

func TestAStepRunsOncePerPeriodUntilItsContextEnds(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const period = time.Minute
		ctx, cancel := context.WithCancel(t.Context())
		var ran atomic.Int32
		done := make(chan struct{})
		go func() {
			defer close(done)
			pulse.Every(ctx, period, func(context.Context) { ran.Add(1) })
		}()

		time.Sleep(period - time.Second)
		synctest.Wait()
		if got := ran.Load(); got != 0 {
			t.Fatalf("the step ran %d times before the first period, want none", got)
		}
		time.Sleep(2 * period)
		synctest.Wait()
		cancel()
		<-done

		if got := ran.Load(); got != 2 {
			t.Fatalf("the step ran %d times, want one per period", got)
		}
	})
}
