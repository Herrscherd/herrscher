// Package daemonlock keeps two daemons from serving the same world: one lock per state file, and one per instance.
//
// Both are advisory and held by the process, not by a file: the kernel releases them when the daemon exits, however it exits, so a crash never leaves a lock nobody can clear.
package daemonlock

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/internal/filelock"
)

const (
	dirMode      = 0o700
	pidReadBytes = 32
)

// State claims the right to serve one state file, and returns the release. A HeldError reports another daemon that serves it.
//
// Two daemons sharing a state file connect to the same gateways with the same credentials, so every message is delivered and answered twice, and both supervise the same sessions down to the same control socket. The second daemon is refused here, at the one place that can still explain why.
func State(statePath string) (func(), error) {
	path := StatePath(statePath)
	if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
		return nil, &UnusableError{Lock: path, Cause: err}
	}
	lock, err := take(path)
	if err != nil {
		return nil, err
	}
	if lock.release == nil {
		return nil, &HeldError{StatePath: statePath, PID: lock.holder}
	}
	return lock.release, nil
}

// StatePath is the lock of a state file. It sits beside the state file rather than being it, so a stale lock can be reasoned about without risking the state itself.
func StatePath(statePath string) string {
	dir, base := filepath.Split(statePath)
	return filepath.Join(dir, "."+base+".lock")
}

type attempt struct {
	release func()
	holder  int
}

func take(path string) (attempt, error) {
	file, err := open(path)
	if err != nil {
		return attempt{}, &UnusableError{Lock: path, Cause: err}
	}
	locked, err := filelock.TryLock(file)
	if err != nil {
		obs.CloseRead(file)
		return attempt{}, &UnusableError{Lock: path, Cause: err}
	}
	if !locked {
		defer obs.CloseRead(file)
		return attempt{holder: readPID(file)}, nil
	}
	if err := file.Truncate(0); err == nil {
		obs.LogWriteFailure(file.WriteAt([]byte(strconv.Itoa(os.Getpid())), 0))
	}
	return attempt{release: func() { obs.CloseRead(file) }}, nil
}

func open(path string) (*os.File, error) {
	dir, name := filepath.Split(path)
	root, err := os.OpenRoot(filepath.Clean(dir))
	if err != nil {
		return nil, err
	}
	defer obs.CloseRead(root)
	return filelock.OpenIn(root, name)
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
