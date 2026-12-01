package host

import (
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const (
	settingDeferredTools = "deferred-tools"
	settingEnabled       = "true"
	deferredVendorParam  = "Vendor"
	deferredToolsKey     = "deferred_tools.unsupported"
)

// ErrDeferredToolsUnsupported reports a session that asks for deferred tools on a backend whose manifest does not offer them.
var ErrDeferredToolsUnsupported = errors.New("backend offers no deferred tools")

func checkDeferredTools(messages *hostMessages, plugin contracts.Plugin, req BackendRequest) error {
	if !req.DeferredTools || plugin.Manifest.Capabilities.DeferredTools {
		return nil
	}
	return wrapHost(messages, ErrDeferredToolsUnsupported, deferredToolsKey, map[string]any{deferredVendorParam: plugin.Manifest.Kind})
}
