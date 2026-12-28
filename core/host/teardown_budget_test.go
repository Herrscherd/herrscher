package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/session/presence"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func TestBridgeTermGraceIsBelowTeardownBudget(t *testing.T) {
	if budget := defaultTeardownGrace - presence.LateShare(defaultTeardownGrace); supervisor.BridgeTermGrace >= budget {
		t.Fatalf("BridgeTermGrace = %v must stay below the teardown budget %v", supervisor.BridgeTermGrace, budget)
	}
}
