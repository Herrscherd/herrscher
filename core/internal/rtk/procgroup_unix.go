//go:build unix

package rtk

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

type processGroup struct{}

func newProcessGroup(cmd *exec.Cmd) (*processGroup, error) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return killProcessGroup(cmd) }
	return &processGroup{}, nil
}

func (*processGroup) adopt(*os.Process) error { return nil }

func (*processGroup) release() error { return nil }

func killProcessGroup(cmd *exec.Cmd) error {
	err := syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		return nil
	}
	return err
}
