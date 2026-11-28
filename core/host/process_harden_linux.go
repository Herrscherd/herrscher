//go:build linux

package host

import "golang.org/x/sys/unix"

func setNotDumpable() error {
	return unix.Prctl(unix.PR_SET_DUMPABLE, 0, 0, 0, 0)
}
