package supervisor

import (
	"errors"
	"os/exec"
)

const (
	sigkillExitCode = 137
	sigkillState    = "signal: killed"
)

// MemoryKilled reports whether a bridge ended by SIGKILL, the way the memory ceiling of its unit or the kernel out-of-memory killer ends a process, rather than by an exit of its own.
func MemoryKilled(err error) bool {
	var exited *exec.ExitError
	if !errors.As(err, &exited) {
		return false
	}
	return exited.ExitCode() == sigkillExitCode || exited.String() == sigkillState
}
