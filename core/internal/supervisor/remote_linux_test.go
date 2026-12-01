//go:build linux

package supervisor

import (
	"context"
	"syscall"
	"testing"
)

func TestRemoteRunDiesWithTheDaemon(t *testing.T) {
	s := remoteSupervisor(t)
	cmd, err := s.bridgeCommand(context.Background(), ephemeralSession("s1"))
	if err != nil {
		t.Fatal(err)
	}
	if cmd.SysProcAttr == nil || cmd.SysProcAttr.Pdeathsig != syscall.SIGKILL {
		t.Fatalf("the ssh of a remote run must die with the daemon, got %+v", cmd.SysProcAttr)
	}
}
