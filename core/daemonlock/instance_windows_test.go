//go:build windows

package daemonlock

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
)

func TestInstanceMutexRefusesASecondDaemonUntilTheFirstReleasesIt(t *testing.T) {
	release, err := Instance(runtimedir.Layout{}, "daemonlock-test")
	if err != nil {
		t.Fatalf("Instance = %v", err)
	}
	if _, err = Instance(runtimedir.Layout{}, "daemonlock-test"); err == nil {
		t.Fatal("a second Instance was accepted")
	}
	if _, held := errors.AsType[*InstanceHeldError](err); !held {
		t.Fatalf("second Instance = %v, want an InstanceHeldError", err)
	}
	release()
	again, err := Instance(runtimedir.Layout{}, "daemonlock-test")
	if err != nil {
		t.Fatalf("Instance once released = %v", err)
	}
	again()
}
