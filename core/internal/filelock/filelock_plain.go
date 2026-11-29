//go:build !unix && !windows

package filelock

import "os"

// TryLock fails on this platform, which offers no file lock to take.
func TryLock(*os.File) (bool, error) { return false, ErrUnsupportedPlatform }

// TryLockShared fails on this platform, which offers no file lock to take.
func TryLockShared(*os.File) (bool, error) { return false, ErrUnsupportedPlatform }
