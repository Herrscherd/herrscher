// Package filelock takes exclusive advisory locks on files that several
// processes share. The platform primitive lives here once, so every lock of
// the host and of its credentials is taken the same way on every system.
package filelock

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"time"
)

const (
	lockFileMode = os.FileMode(0o600)
	pollInterval = 20 * time.Millisecond
)

// ErrNotOwned reports a lock file that another user owns.
var ErrNotOwned = errors.New("the lock file is not owned by this user")

// ErrSymlink reports a lock path that is a symbolic link.
var ErrSymlink = errors.New("the lock file is a symbolic link")

// ErrUnsupportedPlatform reports that this platform has no file lock to take.
var ErrUnsupportedPlatform = errors.New("this platform has no file lock")

// Acquire waits until the exclusive lock of path is free and returns the
// function that releases it. It stops with the error of ctx when ctx ends
// first.
func Acquire(ctx context.Context, path string) (func(), error) {
	return acquire(ctx, func() (*os.File, error) { return Open(path) }, TryLock)
}

// AcquireIn is Acquire for the file name inside root, every step of which stays confined to root.
func AcquireIn(ctx context.Context, root *os.Root, name string) (func(), error) {
	return acquire(ctx, func() (*os.File, error) { return openIn(root, name) }, TryLock)
}

// AcquireShared waits until no exclusive lock holds path and takes a shared
// one, which other shared holders may hold at the same time. It returns the
// function that releases it, and stops with the error of ctx when ctx ends
// first.
func AcquireShared(ctx context.Context, path string) (func(), error) {
	return acquire(ctx, func() (*os.File, error) { return Open(path) }, TryLockShared)
}

// TryAcquireAndRemove takes the exclusive lock of path without waiting. It
// returns the function that removes the file and then releases the lock, and
// true, or false when another holder has the lock. A holder that opened the
// file before another one removed it finds the path gone or replaced, and
// opens it again, so two holders never share a removed file. On Windows an
// open file cannot be removed: the removal then fails and the file stays.
func TryAcquireAndRemove(path string) (func(), bool, error) {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, false, err
	}
	release, held, err := TryAcquireAndRemoveIn(root, filepath.Base(path))
	if err != nil || !held {
		return nil, false, errors.Join(err, root.Close())
	}
	return func() {
		release()
		if closeErr := root.Close(); closeErr != nil {
			slog.Warn("close lock directory", "err", closeErr)
		}
	}, true, nil
}

// TryAcquireAndRemoveIn is TryAcquireAndRemove for the file name inside root, every step of which, the lock and its removal included, stays confined to root.
func TryAcquireAndRemoveIn(root *os.Root, name string) (func(), bool, error) {
	for {
		file, err := openIn(root, name)
		if err != nil {
			return nil, false, err
		}
		release, state, err := attemptLockIn(file, root, name)
		if err != nil {
			return nil, false, err
		}
		switch state {
		case lockHeld:
			return release, true, nil
		case lockBusy:
			return nil, false, nil
		case lockStale:
		}
	}
}

type lockState int

const (
	lockHeld lockState = iota
	lockBusy
	lockStale
)

func attemptLockIn(file *os.File, root *os.Root, name string) (func(), lockState, error) {
	locked, err := TryLock(file)
	if err != nil {
		closeFile(file)
		return nil, lockBusy, err
	}
	if !locked {
		closeFile(file)
		return nil, lockBusy, nil
	}
	current, err := isPathIn(file, root, name)
	if err != nil {
		closeFile(file)
		return nil, lockBusy, err
	}
	if !current {
		closeFile(file)
		return nil, lockStale, nil
	}
	return func() {
		if removeErr := root.Remove(name); removeErr != nil && !errors.Is(removeErr, fs.ErrNotExist) {
			slog.Warn("remove lock file", "err", removeErr)
		}
		closeFile(file)
	}, lockHeld, nil
}

func isPathIn(file *os.File, root *os.Root, name string) (bool, error) {
	opened, err := file.Stat()
	if err != nil {
		return false, err
	}
	current, err := root.Stat(name)
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return os.SameFile(opened, current), nil
}

func acquire(ctx context.Context, open func() (*os.File, error), try func(*os.File) (bool, error)) (func(), error) {
	file, err := open()
	if err != nil {
		return nil, err
	}
	for {
		locked, lockErr := try(file)
		if lockErr != nil {
			closeFile(file)
			return nil, lockErr
		}
		if locked {
			return func() { closeFile(file) }, nil
		}
		select {
		case <-ctx.Done():
			closeFile(file)
			return nil, ctx.Err()
		case <-time.After(pollInterval):
		}
	}
}

func closeFile(file *os.File) {
	if err := file.Close(); err != nil {
		slog.Warn("close lock file", "err", err)
	}
}
