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
	"time"

	"github.com/Herrscherd/herrscher/internal/localname"
)

const (
	lockFileMode       = os.FileMode(0o600)
	pollInterval       = 20 * time.Millisecond
	removalDenialLimit = 2 * time.Second
)

// ErrNotOwned reports a lock file that another user owns.
var ErrNotOwned = errors.New("the lock file is not owned by this user")

// ErrSymlink reports a lock path that is a symbolic link.
var ErrSymlink = errors.New("the lock file is a symbolic link")

// ErrUnsupportedPlatform reports that this platform has no file lock to take.
var ErrUnsupportedPlatform = errors.New("this platform has no file lock")

// AcquireIn waits until the exclusive lock of the file name inside root is free and returns the function that releases
// it. It stops with the error of ctx when ctx ends first. Every step stays confined to root.
func AcquireIn(ctx context.Context, root *os.Root, name string) (func(), error) {
	if err := localname.Check(name); err != nil {
		return nil, err
	}
	return acquire(ctx, func() (*os.File, error) { return openIn(root, name) }, TryLock)
}

// OpenIn opens or creates the lock file name inside root. It refuses a name that is not local to root, a symbolic link and a file that another user owns.
func OpenIn(root *os.Root, name string) (*os.File, error) {
	if err := localname.Check(name); err != nil {
		return nil, err
	}
	return openIn(root, name)
}

// AcquireSharedIn waits until no exclusive lock holds the file name inside root and takes a shared one, which other
// shared holders may hold at the same time. It returns the function that releases it, and stops with the error of ctx
// when ctx ends first. Every step stays confined to root.
func AcquireSharedIn(ctx context.Context, root *os.Root, name string) (func(), error) {
	if err := localname.Check(name); err != nil {
		return nil, err
	}
	return acquire(ctx, func() (*os.File, error) { return openIn(root, name) }, TryLockShared)
}

// AcquireAndRemoveIn waits until the exclusive lock of the file name inside root is free and takes it. It returns the
// function that removes the file and then releases the lock, and it stops with the error of ctx when ctx ends first. A
// holder that opened the file before another one removed it finds the name gone or replaced, and opens it again, so
// two holders never share a removed file. On Windows an open file cannot be removed: the removal then fails and the
// file stays. A refusal of access that lasts longer than two seconds is returned as it is, while a lock another holder
// keeps waits for ctx.
func AcquireAndRemoveIn(ctx context.Context, root *os.Root, name string) (func(), error) {
	if err := localname.Check(name); err != nil {
		return nil, err
	}
	attempt := func() (func(), lockState, error) { return attemptRemovableIn(root, name) }
	return acquireRemovable(ctx, attempt, isPendingDeletion, removalDenialLimit)
}

func acquireRemovable(ctx context.Context, attempt func() (func(), lockState, error), denied func(error) bool, denialLimit time.Duration) (func(), error) {
	var denials removalDenials
	for {
		release, state, err := attempt()
		switch {
		case err == nil && state == lockHeld:
			return release, nil
		case err == nil && state == lockStale:
		case err == nil:
			denials.reset()
		case !denied(err):
			return nil, err
		case denials.exceeded(denialLimit):
			return nil, err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(pollInterval):
		}
	}
}

type removalDenials struct {
	since time.Time
}

func (d *removalDenials) exceeded(limit time.Duration) bool {
	if d.since.IsZero() {
		d.since = time.Now()
	}
	return time.Since(d.since) >= limit
}

func (d *removalDenials) reset() {
	d.since = time.Time{}
}

// TryAcquireAndRemoveIn takes the exclusive lock of the file name inside root without waiting. It returns the function that removes the file and then releases the lock, and true, or false when another holder has the lock or the name is replaced at every one of a few attempts. An error opening the file is returned. A holder that opened the file before another one removed it finds the name gone or replaced, and opens it again, so two holders never share a removed file.
func TryAcquireAndRemoveIn(root *os.Root, name string) (func(), bool, error) {
	if err := localname.Check(name); err != nil {
		return nil, false, err
	}
	for range tryAcquireAttempts {
		release, state, err := attemptRemovableIn(root, name)
		if err != nil {
			return nil, false, err
		}
		if state == lockHeld {
			return release, true, nil
		}
		if state == lockBusy {
			return nil, false, nil
		}
	}
	return nil, false, nil
}

const tryAcquireAttempts = 8

type lockState int

const (
	lockHeld lockState = iota
	lockBusy
	lockStale
)

func attemptRemovableIn(root *os.Root, name string) (func(), lockState, error) {
	file, err := openIn(root, name)
	if err != nil {
		return nil, lockBusy, err
	}
	return attemptLockIn(file, root, name)
}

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

func symlinkOr(root *os.Root, name string, openErr error) error {
	info, err := root.Lstat(name)
	if err == nil && refusesLink(info) {
		return ErrSymlink
	}
	return openErr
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
