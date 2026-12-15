//go:build unix

package filelock

import (
	"errors"
	"io/fs"
	"os"
	"syscall"

	"golang.org/x/sys/unix"

	"github.com/Herrscherd/herrscher/internal/localname"
)

// OpenIn opens or creates the lock file name inside root for the owner only. It refuses a symbolic link and a file
// owned by another user.
func OpenIn(root *os.Root, name string) (*os.File, error) {
	if err := localname.Check(name); err != nil {
		return nil, err
	}
	file, err := root.OpenFile(name, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, lockFileMode)
	if err != nil {
		return nil, symlinkOr(root, name, err)
	}
	if err := checkOwner(file, os.Getuid()); err != nil {
		closeFile(file)
		return nil, err
	}
	return file, nil
}

func refusesLink(info fs.FileInfo) bool {
	return info.Mode()&fs.ModeSymlink != 0
}

func checkOwner(file *os.File, uid int) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); ok && int(stat.Uid) != uid {
		return ErrNotOwned
	}
	return nil
}

// TryLockShared takes a shared lock of f without waiting. It reports false
// when another process holds the exclusive lock.
func TryLockShared(f *os.File) (bool, error) {
	return flock(f, unix.LOCK_SH)
}

// TryLock takes the exclusive lock of f without waiting. It reports false when
// another process holds it. The lock is released when f is closed.
func TryLock(f *os.File) (bool, error) {
	return flock(f, unix.LOCK_EX)
}

func flock(f *os.File, how int) (bool, error) {
	err := unix.Flock(int(f.Fd()), how|unix.LOCK_NB)
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, unix.EWOULDBLOCK):
		return false, nil
	default:
		return false, err
	}
}
