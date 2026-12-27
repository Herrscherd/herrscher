package host

import "testing"

func TestALaunchHasNoFallbackWhenItIsOff(t *testing.T) {
	if launchFallback(nil) != nil {
		t.Fatal("a launch switches accounts although the account fallback is off")
	}
	if launchFallback(newAccountFallback(nil)) == nil {
		t.Fatal("a launch cannot switch accounts although the account fallback is on")
	}
}
