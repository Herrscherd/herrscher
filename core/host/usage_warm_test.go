package host

import (
	"context"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/usage"
)

func TestWarmReadsNoLimitsWhenItsContextEndsDuringTheLedgerRead(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		var reads atomic.Int32
		source := newFallbackSource(t, func(context.Context, contracts.ProbeAccess) (contracts.LimitReport, error) {
			reads.Add(1)
			return contracts.LimitReport{}, nil
		}, "work")
		ctx, cancel := context.WithCancel(t.Context())
		source.ledger = usage.Ledger{Dir: t.TempDir(), Now: func() time.Time {
			cancel()
			return time.Now()
		}, Log: discardUsageLog()}

		source.warm(ctx)
		synctest.Wait()

		if got := reads.Load(); got != 0 {
			t.Fatalf("limits read %d times after the context ended, want none", got)
		}
	})
}
