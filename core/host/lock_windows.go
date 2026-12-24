//go:build windows

package host

import (
	"errors"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"

	"golang.org/x/sys/windows"

	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
)

func lockInstance(messages *clitext.Messages, _ runtimedir.Layout, instanceID string) (func(), error) {
	name := `Local\herrscher-instance-` + instanceID
	mutexName, err := windows.UTF16PtrFromString(name)
	if err != nil {
		return nil, messages.CausedFailure(i18n.English, err, clitext.LockState, nil)
	}
	handle, err := windows.CreateMutex(nil, false, mutexName)
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		obs.LogCleanup(windows.CloseHandle(handle))
		return nil, messages.CausedFailure(i18n.English, errInstanceLocked, clitext.DaemonInstanceLocked, map[string]any{clitext.ParamVaultPath: name})
	}
	if err != nil {
		return nil, messages.CausedFailure(i18n.English, err, clitext.LockState, nil)
	}
	return func() { obs.LogCleanup(windows.CloseHandle(handle)) }, nil
}
