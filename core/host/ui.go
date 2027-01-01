package host

import (
	"context"
	"path/filepath"

	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/healthcheck"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/accessview"
	"github.com/Herrscherd/herrscher/core/internal/ui"
	"github.com/Herrscherd/herrscher/core/internal/ui/uicmd"
)

const (
	uiAppsDir     = "apps"
	uiProfilesDir = "interface"
)

func newInterfaceNeeds(reg *cli.Registry, options Options, store *state.State, stateDir string, connectors func() []string) uicmd.Needs {
	installed := ui.NewInstalled(plugin.Default.Plugins, connectors, func() []command.Facts { return reg.Index().Leaves() })
	log := operatorLogger(options.Warnings)
	apps := ui.NewApps(filepath.Join(stateDir, uiAppsDir), personIn(store), installed, log)
	return uicmd.Needs{
		Language:   options.operatorLanguage,
		Interfaces: ui.NewInterfaces(installed, apps, log),
		Apps:       apps,
		Profiles:   ui.NewProfiles(filepath.Join(stateDir, uiProfilesDir), personIn(store)),
	}
}

func personIn(store *state.State) ui.PersonOf {
	return func(ctx context.Context) string {
		actor, err := accessview.Of(store).Actor(authz.PrincipalFrom(ctx))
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
