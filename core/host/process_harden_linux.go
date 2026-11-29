//go:build linux

package host

import (
	"errors"

	"golang.org/x/sys/unix"
)

func setNotDumpable() error {
	dumpableErr := unix.Prctl(unix.PR_SET_DUMPABLE, 0, 0, 0, 0)
	return errors.Join(dumpableErr, setCoreLimitToZero())
}

func setCoreLimitToZero() error {
	var core unix.Rlimit
	if err := unix.Getrlimit(unix.RLIMIT_CORE, &core); err != nil {
		return err
	}
	core.Cur = 0
	return unix.Setrlimit(unix.RLIMIT_CORE, &core)
}
