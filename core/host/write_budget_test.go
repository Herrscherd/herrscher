package host

import (
	"io"
	"testing"
	"time"
)

func TestWriteBudgetExpiresAtTheWarningBudget(t *testing.T) {
	sink := newWarningSink(newHostMessages(), io.Discard, func(int) string { return "" }, discardLogger())
	started := time.Now()
	expired, stop := writeBudget(sink.budget)
	defer stop()
	<-expired
	elapsed := time.Since(started)
	t.Logf("write budget expired after %d ms, want about %d ms", elapsed.Milliseconds(), sink.budget.Milliseconds())
	if elapsed < sink.budget || elapsed > sink.budget*3/2 {
		t.Fatalf("the write budget expired after %d ms, want about %d ms", elapsed.Milliseconds(), sink.budget.Milliseconds())
	}
}
