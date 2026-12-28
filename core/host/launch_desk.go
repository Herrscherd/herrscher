package host

import (
	"io"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/agentlaunch"
	"github.com/Herrscherd/herrscher/core/backends"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/connection/launchenv"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/hostview"
	"github.com/Herrscherd/herrscher/core/internal/state/launchview"
	"github.com/Herrscherd/herrscher/core/internal/usagefeed"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

type launchAssembly struct {
	messages       *clitext.Messages
	store          *state.State
	agents         *agent.Store
	models         *modelcatalog.Discovery
	placer         hostview.Placer
	connections    *connection.Directory
	backendEnabled func(vendor string) (bool, error)
	outage         launchenv.Outage
	fallback       *usagefeed.Fallback
	defaultCmd     string
	warnings       io.Writer
}

func newLaunchChooser(assembly launchAssembly) *launch.Chooser {
	log := operatorLogger(assembly.warnings)
	return launch.New(launch.Needs{
		Agents: launchview.Agents{Store: assembly.agents, Log: log},
		Vendors: launchview.Vendors{
			Chooser:    func() backends.Chooser { return agentlaunch.Installed(assembly.models) },
			Configured: assembly.backendEnabled,
			Outage:     assembly.outage,
		},
		Models: launchview.Models{Catalog: assembly.models, Installed: contracts.Default.Backends},
		Accounts: launchview.Accounts{
			Store:       assembly.store,
			Local:       agentlaunch.LocalProfiles(assembly.messages),
			Hosts:       assembly.placer,
			Connections: assembly.connections,
			Fallback:    launchFallback(assembly.fallback),
		},
		DefaultCmd: assembly.defaultCmd,
		Log:        log,
	})
}

func launchFallback(fallback *usagefeed.Fallback) launchview.Fallback {
	if fallback == nil {
		return nil
	}
	return fallback
}
