//go:build linux

package supervisor

import (
	"context"
	"syscall"
	"testing"
)

func TestRemoteSSHClientArmsPdeathsig(t *testing.T) {
	s := remoteSupervisor(t)
	cmd, err := s.bridgeCommand(context.Background(), ephemeralSession("s1"))
	if err != nil {
		t.Fatal(err)
	}
	if cmd.SysProcAttr == nil || cmd.SysProcAttr.Pdeathsig != syscall.SIGKILL {
		t.Fatalf("the ssh client of a remote run must get SIGKILL with its parent thread, got %+v", cmd.SysProcAttr)
	}
}
