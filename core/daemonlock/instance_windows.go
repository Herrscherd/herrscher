//go:build windows

package daemonlock

import (
	"errors"

	"golang.org/x/sys/windows"

	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
)

// Instance claims the right to serve one instance of this user, whatever its state file, and returns the release. An InstanceHeldError reports another daemon that serves it.
func Instance(_ runtimedir.Layout, instanceID string) (func(), error) {
	name := `Local\herrscher-instance-` + instanceID
	mutexName, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, &UnusableError{Lock: name, Cause: err}
	}
	handle, err := windows.CreateMutex(nil, false, mutexName)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		obs.LogCleanup(windows.CloseHandle(handle))
		return nil, &InstanceHeldError{Lock: name}
	}
	if err != nil {
		return nil, &UnusableError{Lock: name, Cause: err}
	}
	return func() { obs.LogCleanup(windows.CloseHandle(handle)) }, nil
}
