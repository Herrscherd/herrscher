package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/usagefeed"
)

func TestALaunchHasNoFallbackWhenItIsOff(t *testing.T) {
	if launchFallback(nil) != nil {
		t.Fatal("a launch switches accounts although the account fallback is off")
	}
	if launchFallback(&usagefeed.Fallback{}) == nil {
		t.Fatal("a launch cannot switch accounts although the account fallback is on")
	}
}
