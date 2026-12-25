package warnsink

import (
	"testing"
	"testing/synctest"
	"time"
)

func TestWriteBudgetExpiresAtTheBudgetItIsGiven(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		const budget = 25 * time.Millisecond
		started := time.Now()
		expired, stop := Budget(budget)
		defer stop()
		<-expired
		if elapsed := time.Since(started); elapsed != budget {
			t.Fatalf("the write budget expired after %v, want it at %v", elapsed, budget)
		}
	})
}
