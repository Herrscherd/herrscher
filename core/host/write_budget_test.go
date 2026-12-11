package host

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestWriteBudgetExpiresAtTheBudgetItIsGiven(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		started := time.Now()
		expired, stop := writeBudget(fastWarningBudget)
		defer stop()
		<-expired
		if elapsed := time.Since(started); elapsed != fastWarningBudget {
			t.Fatalf("the write budget expired after %v, want it at %v", elapsed, fastWarningBudget)
		}
	})
}
