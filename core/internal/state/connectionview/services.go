package connectionview

import (
	"path/filepath"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/connection/hosted"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

// Services lists the service of every declared connector on the catalogues of partDir, each knowing the families of the others.
func Services(partDir string, store *state.State, declared []*contracts.Connector) []connectors.Service {
	services := make([]connectors.Service, 0, len(declared))
	for _, connector := range declared {
		services = append(services, Service(partDir, store, connector).WithPeerFamilies(declared))
	}
	return services
}

// Service is the service of connector on the catalogue of partDir, which follows the sessions and the schedules of store when there is one.
func Service(partDir string, store *state.State, connector *contracts.Connector) connectors.Service {
	catalog := connectors.Open(partDir, connector.Family())
	service := connectors.NewService(catalog, connector).Protecting(agent.ControlPaths())
	if store == nil {
		return service
	}
	return service.Tracking(Sessions{Store: store}).Planned(Agenda{Store: store})
}

// Ground is where the connectors of the state at statePath keep their files: beside it, clear of the files the host already keeps there.
func Ground(statePath string, reserved []string) hosted.Ground {
	return hosted.Ground{Dir: filepath.Dir(statePath), Neighbours: neighbours(statePath), Reserved: reserved}
}
