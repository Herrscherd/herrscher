package host

import (
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	settingDeferredTools = "deferred-tools"
	settingEnabled       = "true"
)

// ErrDeferredToolsUnsupported reports a session that asks for deferred tools on a backend whose manifest does not offer them.
var ErrDeferredToolsUnsupported = errors.New("backend offers no deferred tools")

func checkDeferredTools(plugin contracts.Plugin, req BackendRequest) error {
	if !req.DeferredTools || plugin.Manifest.Capabilities.DeferredTools {
		return nil
	}
	return ErrDeferredToolsUnsupported
}
