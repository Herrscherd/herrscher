package host

import (
	"context"
	"path/filepath"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/healthcheck"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/ui"
	"github.com/Herrscherd/herrscher/core/internal/ui/uicmd"
)

const (
	uiAppsDir     = "apps"
	uiProfilesDir = "interface"
)

func mountUI(reg *cli.Registry, options Options, store *state.State, stateDir string, connectors func() []string) (*ui.Interfaces, error) {
	installed := ui.Installed{
		Plugins:    contracts.Default.Plugins,
		Connectors: connectors,
		Commands:   func() []contracts.Facts { return reg.Index().Leaves() },
	}
	log := operatorLogger(options.Warnings)
	apps := ui.NewApps(filepath.Join(stateDir, uiAppsDir), personIn(store), installed, log)
	interfaces := ui.NewInterfaces(installed, apps, log)
	return interfaces, uicmd.Mount(reg, uicmd.Needs{
		Language:   options.operatorLanguage,
		Interfaces: interfaces,
		Apps:       apps,
		Profiles:   ui.NewProfiles(filepath.Join(stateDir, uiProfilesDir), personIn(store)),
	})
}

func personIn(store *state.State) ui.PersonOf {
	return func(ctx context.Context) string {
		actor, err := actorOfPrincipal(store, authz.PrincipalFrom(ctx))
		if err != nil {
			return ""
		}
		return actor.Person
	}
}

func rejectedInterfaces(interfaces *ui.Interfaces) func() []healthcheck.RejectedInterface {
	return func() []healthcheck.RejectedInterface {
		var told []healthcheck.RejectedInterface
		for _, rejected := range interfaces.Rejected() {
			told = append(told, healthcheck.RejectedInterface(rejected))
		}
		return told
	}
}
