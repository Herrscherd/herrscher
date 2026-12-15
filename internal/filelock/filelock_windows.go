//go:build windows

package filelock

import (
	"errors"
	"io/fs"
	"os"
	"syscall"

	"golang.org/x/sys/windows"

	"github.com/Herrscherd/herrscher/internal/localname"
)

const lockedOffset = 1 << 20

// OpenIn opens or creates the lock file name inside root. It refuses a symbolic link or any other reparse point, as
// the unix open refuses a symbolic link.
func OpenIn(root *os.Root, name string) (*os.File, error) {
	if err := localname.Check(name); err != nil {
		return nil, err
	}
	file, err := root.OpenFile(name, os.O_CREATE|os.O_RDWR, lockFileMode)
	if err != nil {
		return nil, symlinkOr(root, name, err)
	}
	if err := refuseReparsePoint(windows.Handle(file.Fd())); err != nil {
		closeFile(file)
		return nil, err
	}
	return file, nil
}

func refusesLink(info fs.FileInfo) bool {
	if info.Mode()&fs.ModeSymlink != 0 {
		return true
	}
	attrs, ok := info.Sys().(*syscall.Win32FileAttributeData)
	return ok && attrs.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0
}

func refuseReparsePoint(handle windows.Handle) error {
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &info); err != nil {
		return err
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return ErrSymlink
	}
	return nil
}

// TryLock takes the exclusive lock of f without waiting. It reports false when
// another process holds it.
func TryLock(f *os.File) (bool, error) {
	return lockFile(f, windows.LOCKFILE_EXCLUSIVE_LOCK)
}

// TryLockShared takes a shared lock of f without waiting. It reports false
// when another process holds the exclusive lock.
func TryLockShared(f *os.File) (bool, error) {
	return lockFile(f, 0)
}

func lockFile(f *os.File, mode uint32) (bool, error) {
	err := windows.LockFileEx(windows.Handle(f.Fd()), mode|windows.LOCKFILE_FAIL_IMMEDIATELY, 0, 1, 0, &windows.Overlapped{Offset: lockedOffset})
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, windows.ERROR_LOCK_VIOLATION):
		return false, nil
	default:
		return false, err
	}
}
