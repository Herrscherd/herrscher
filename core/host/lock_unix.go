//go:build unix

package host

import (
	"errors"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"

	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
)

func lockInstance(messages *clitext.Messages, layout runtimedir.Layout, instanceID string) (func(), error) {
	path := layout.Lock(instanceID)
	if err := ensureRuntimeDir(messages, layout, path); err != nil {
		return nil, err
	}
	release, err := takeLock(messages, path)
	if _, ok := errors.AsType[*lockTakenError](err); ok {
		return nil, messages.CausedFailure(i18n.English, errInstanceLocked, clitext.DaemonInstanceLocked, map[string]any{clitext.ParamVaultPath: path})
	}
	return release, err
}
