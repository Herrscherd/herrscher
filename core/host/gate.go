package host

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/localized"
)

func ungatedBackend(vendor string) error {
	if vendor == "" {
		return approval.ErrBackendUnnamed
	}
	backends := plugin.Default.Backends()
	for idx := range backends {
		if backends[idx].Manifest.Kind == vendor {
			return ungatedBy(backends[idx].Manifest.Capabilities)
		}
	}
	return &approval.UnknownBackendError{Vendor: vendor}
}

func ungatedBy(capabilities contracts.Capabilities) error {
	switch {
	case capabilities.Gate == contracts.GrainTool:
		return nil
	case capabilities.GateWhy == "":
		return approval.ErrNoChannel
	}
	return localized.CauseError(capabilities.GateWhy)
}
