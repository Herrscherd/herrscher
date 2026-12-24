package host

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"

	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/internal/filelock"
)

// StateLockPath is the lock a daemon holds for the whole time it serves. It sits
// beside the state file rather than being the state file, so a stale lock can be
// reasoned about without risking the state itself.
func StateLockPath(statePath string) string {
	dir, base := filepath.Split(statePath)
	return filepath.Join(dir, "."+base+".lock")
}

func connectionIDLockPath(statePath string) string {
	dir, base := filepath.Split(statePath)
	return filepath.Join(dir, "."+base+".connections.lock")
}

func lockConnectionIDs(ctx context.Context, statePath string) (func(), error) {
	dir, name := splitLockPath(connectionIDLockPath(statePath))
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	release, err := filelock.AcquireIn(ctx, root, name)
	if err != nil {
		return nil, errors.Join(err, root.Close())
	}
	return func() {
		release()
		obs.LogCleanup(root.Close())
	}, nil
}

func splitLockPath(path string) (string, string) {
	dir, name := filepath.Split(path)
	return filepath.Clean(dir), name
}

func openLockFile(path string) (*os.File, error) {
	dir, name := splitLockPath(path)
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	file, err := filelock.OpenIn(root, name)
	obs.LogCleanup(root.Close())
	return file, err
}

// LockState claims the right to serve for one state file and returns the release.
//
// Two daemons sharing a state file is not a smaller version of one daemon: both
// connect to the same gateways with the same credentials, so every message is
// delivered and answered twice, and both supervise the same sessions down to the
// same control socket, where the second bridge overwrites the first. The symptom
// is a bot that replies twice and bills twice, which reads as a routing bug and
// is not one, so the second daemon is refused here, at the one place that can
// still explain why.
//
// The lock is advisory and held by the process, not the file: it is released by
// the kernel when the daemon exits, however it exits, so a crash never leaves a
// lock nobody can clear. The pid is written for the error message alone; nothing
// reads it to make a decision.
func LockState(owner *clitext.Messages, statePath string) (func(), error) {
	release, err := takeLock(owner, StateLockPath(statePath))
	if taken, ok := errors.AsType[*lockTakenError](err); ok {
		return nil, &lockHeldError{StatePath: statePath, Holder: taken.Holder}
	}
	return release, err
}

// IsStateLockHeld reports whether LockState failed because another process holds the state lock, as opposed to the lock file being unusable.
func IsStateLockHeld(err error) bool {
	_, held := errors.AsType[*lockHeldError](err)
	return held
}

type lockTakenError struct {
	Holder string
}

func (e *lockTakenError) Error() string {
	return "lock held by another process" + e.Holder
}

type lockOpenError struct {
	err error
}

func (e *lockOpenError) Error() string {
	return e.err.Error()
}

func (e *lockOpenError) Unwrap() error {
	return e.err
}

func lockOpenFailure(err error) error {
	if errors.Is(err, fs.ErrPermission) || errors.Is(err, syscall.EROFS) {
		return &lockOpenError{err: err}
	}
	return err
}

func takeLock(messages *clitext.Messages, path string) (func(), error) {
	if err := os.MkdirAll(filepath.Dir(path), privateDirMode); err != nil {
		return nil, messages.CausedFailure(i18n.English, err, clitext.LockDir, nil)
	}
	lockFile, err := openLockFile(path)
	if err != nil {
		return nil, messages.CausedFailure(i18n.English, lockOpenFailure(err), clitext.LockUnsafe, map[string]any{clitext.ParamVaultPath: path})
	}
	locked, err := filelock.TryLock(lockFile)
	if err != nil {
		obs.CloseRead(lockFile)
		return nil, messages.CausedFailure(i18n.English, err, clitext.LockState, nil)
	}
	if !locked {
		holder := readHolder(lockFile)
		obs.CloseRead(lockFile)
		return nil, &lockTakenError{Holder: holder}
	}
	if err := lockFile.Truncate(0); err == nil {
		obs.LogWriteFailure(lockFile.WriteAt([]byte(strconv.Itoa(os.Getpid())), 0))
	}
	return func() { obs.CloseRead(lockFile) }, nil
}

func readHolder(f *os.File) string {
	pid := readPID(f)
	if pid <= 0 {
		return ""
	}
	return fmt.Sprintf(" (pid %d)", pid)
}

func readPID(file *os.File) int {
	buf := make([]byte, pidReadBytes)
	count, readErr := file.ReadAt(buf, 0)
	obs.LogCleanup(readErr)
	pid, err := strconv.Atoi(strings.TrimSpace(string(buf[:count])))
	if err != nil || pid <= 0 {
		return 0
	}
	return pid
}
