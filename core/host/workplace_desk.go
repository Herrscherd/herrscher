package host

import (
	"io"

	"github.com/Herrscherd/herrscher/core/internal/session/workplace"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/workplaceview"
)

type workplaceAssembly struct {
	store    *state.State
	hosts    workplaceview.Hosts
	forge    workplace.Forge
	warnings io.Writer
}

func newWorkplaces(assembly workplaceAssembly) *workplace.Desk {
	log := operatorLogger(assembly.warnings)
	return workplace.New(workplace.Needs{
		Machines: workplaceview.Machines{Hosts: assembly.hosts},
		Projects: workplaceview.Projects{Store: assembly.store, Log: log},
		Sessions: workplaceview.Sessions{Store: assembly.store},
		Forge:    assembly.forge,
		Log:      log,
	})
}
