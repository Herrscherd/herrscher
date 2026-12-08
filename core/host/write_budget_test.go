package host

import (
	"testing"
	"time"
)

func TestWriteBudgetExpiresAtTheBudgetItIsGiven(t *testing.T) {
	started := time.Now()
	expired, stop := writeBudget(fastWarningBudget)
	defer stop()
	<-expired
	elapsed := time.Since(started)
	t.Logf("write budget expired after %d ms, want about %d ms", elapsed.Milliseconds(), fastWarningBudget.Milliseconds())
	if elapsed < fastWarningBudget || elapsed >= warningWriteBudget {
		t.Fatalf("the write budget expired after %d ms, want it at %d ms, before the %d ms warning budget", elapsed.Milliseconds(), fastWarningBudget.Milliseconds(), warningWriteBudget.Milliseconds())
	}
}
