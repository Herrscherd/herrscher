package agentlaunch

import (
	"log/slog"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/backends"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

// Installed chooses among the backends of this build.
func Installed(models *modelcatalog.Discovery) backends.Chooser {
	return backends.Chooser{Installed: contracts.Default.Backends(), Models: models}
}

// WishOf is what session asks of the backends.
func WishOf(session *state.Session) backends.Wish {
	return backends.Wish{Vendor: session.Vendor, Cmd: session.Cmd, Model: session.ModelID}
}

// DefaultVendor returns what names the vendor of the default model, empty when no default model is set or nothing serves it.
func DefaultVendor(defaultCmd string, models *modelcatalog.Discovery) func() string {
	return func() string {
		modelID := envx.Getenv(modelcatalog.EnvDefaultModel)
		if modelID == "" {
			return ""
		}
		vendor, err := Installed(models).Kind(backends.Wish{Model: modelID, Cmd: defaultCmd})
		if err != nil {
			slog.Warn("usage: default model vendor not resolved", "err", err)
			return ""
		}
		return vendor
	}
}
