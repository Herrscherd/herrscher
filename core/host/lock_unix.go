//go:build unix

package host

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"

	"github.com/Herrscherd/herrscher/core/internal/filelock"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
)

func lockInstance(messages *hostMessages, layout runtimedir.Layout, instanceID string) (func(), error) {
	path := layout.Lock(instanceID)
	if err := ensureRuntimeDir(messages, layout, path); err != nil {
		return nil, err
	}
	release, err := takeLock(messages, path)
	if _, ok := errors.AsType[*lockTakenError](err); ok {
		return nil, wrapHost(messages, errInstanceLocked, "daemon.instance_locked", map[string]any{pathParam: path})
	}
	return release, err
}

func instanceLockHeldElsewhere(layout runtimedir.Layout, instanceID string) bool {
	file, err := os.OpenFile(filepath.Clean(layout.Lock(instanceID)), os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return false
	}
	defer closeRead(file)
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		return false
	}
	free, err := filelock.TryLockShared(file)
	return err == nil && !free
}
