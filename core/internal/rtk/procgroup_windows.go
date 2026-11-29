//go:build windows

package rtk

import (
	"errors"
	"os"
	"os/exec"

	"golang.org/x/sys/windows"
)

type processGroup struct {
	job windows.Handle
}

func newProcessGroup(cmd *exec.Cmd) (*processGroup, error) {
	job, err := windows.CreateJobObject(nil, nil)
	if err != nil {
		return nil, err
	}
	group := &processGroup{job: job}
	cmd.Cancel = func() error { return windows.TerminateJobObject(group.job, 1) }
	return group, nil
}

func (g *processGroup) adopt(process *os.Process) error {
	handle, err := windows.OpenProcess(windows.PROCESS_SET_QUOTA|windows.PROCESS_TERMINATE, false, uint32(process.Pid))
	if err != nil {
		return err
	}
	assignErr := windows.AssignProcessToJobObject(g.job, handle)
	return errors.Join(assignErr, windows.CloseHandle(handle))
}

func (g *processGroup) release() error {
	return errors.Join(windows.TerminateJobObject(g.job, 1), windows.CloseHandle(g.job))
}
