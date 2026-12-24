//go:build windows

package host

import (
	"errors"

	"golang.org/x/sys/windows"

	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
)

func lockInstance(messages *hostMessages, _ runtimedir.Layout, instanceID string) (func(), error) {
	name := `Local\herrscher-instance-` + instanceID
	mutexName, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, wrapHost(messages, err, msgLockState, nil)
	}
	handle, err := windows.CreateMutex(nil, false, mutexName)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		obs.LogCleanup(windows.CloseHandle(handle))
		return nil, wrapHost(messages, errInstanceLocked, msgDaemonInstanceLocked, map[string]any{pathParam: name})
	}
	if err != nil {
		return nil, wrapHost(messages, err, msgLockState, nil)
	}
	return func() { obs.LogCleanup(windows.CloseHandle(handle)) }, nil
}
