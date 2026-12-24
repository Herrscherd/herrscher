package host

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestHostCheckRoundGivesUpOnABlockingProbe(t *testing.T) {
	var readings hostReadings
	withinRound(t.Context(), 100*time.Millisecond, func(ctx context.Context) {
		readings = readHost(ctx, runner.NewSSHVersion(), state.Host{Bin: "herrscher"}, blockingRunner{})
	})
	if !errors.Is(readings.digestErr, context.DeadlineExceeded) {
		t.Fatalf("digest against a blocking host = %v, want the round deadline", readings.digestErr)
	}
	if !errors.Is(readings.loadErr, context.DeadlineExceeded) {
		t.Fatalf("load against a blocking host = %v, want the round deadline", readings.loadErr)
	}
}
