package supervisor

import (
	"errors"
	"os/exec"
	"syscall"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

// MemoryCeilingError reports a bridge killed by SIGKILL while the kernel counted an out-of-memory kill in its cgroup during the run; Limit is the cgroup's memory.max when Bounded is set.
type MemoryCeilingError struct {
	Cause   error
	Limit   uint64
	Bounded bool
}

// Error reports the cause of the exit, as the bridge's exit does.
func (e *MemoryCeilingError) Error() string {
	return e.Cause.Error()
}

// Unwrap returns the exit error that ended the bridge.
func (e *MemoryCeilingError) Unwrap() error {
	return e.Cause
}

func (s *Supervisor) runCommand(cmd *exec.Cmd, sess state.Session) error {
	if sess.Host != "" {
		return cmd.Run()
	}
	return s.runWatched(cmd)
}

func (s *Supervisor) runWatched(cmd *exec.Cmd) error {
	if err := cmd.Start(); err != nil {
		return err
	}
	var counted func() (memoryCounters, bool)
	var before memoryCounters
	var haveBefore bool
	if read, ok := s.memory.watch(cmd.Process.Pid); ok {
		counted = read
		before, haveBefore = read()
	}
	err := cmd.Wait()
	if err == nil || counted == nil || !haveBefore || !killedBySIGKILL(err) {
		return err
	}
	after, ok := counted()
	if !ok || after.oomKills <= before.oomKills {
		return err
	}
	return &MemoryCeilingError{Cause: err, Limit: after.limit, Bounded: after.bounded}
}

func killedBySIGKILL(err error) bool {
	var exited *exec.ExitError
	if !errors.As(err, &exited) {
		return false
	}
	status, ok := exited.Sys().(syscall.WaitStatus)
	return ok && status.Signaled() && status.Signal() == syscall.SIGKILL
}
