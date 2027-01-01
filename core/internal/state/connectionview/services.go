package connectionview

import (
	"path/filepath"

	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/connection/hosted"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

// Services lists the service of every declared connector on the catalogues of partDir, each knowing the families of the others.
func Services(partDir string, store *state.State, declared []*connector.Connector) []connectors.Service {
	services := make([]connectors.Service, 0, len(declared))
	for _, conn := range declared {
		services = append(services, Service(partDir, store, conn).WithPeerFamilies(declared))
	}
	return services
}

// Service is the service of connector on the catalogue of partDir, which follows the sessions and the schedules of store when there is one.
func Service(partDir string, store *state.State, conn *connector.Connector) connectors.Service {
	catalog := connectors.Open(partDir, conn.Family())
	service := connectors.NewService(catalog, conn).Protecting(agent.ControlPaths())
	if store == nil {
		return service
	}
	return service.Tracking(Sessions{Store: store}).Planned(Agenda{Store: store})
}

// Ground is where the connectors of the state at statePath keep their files: beside it, clear of the files the host already keeps there.
func Ground(statePath string, reserved []string) hosted.Ground {
	return hosted.Ground{Dir: filepath.Dir(statePath), Neighbours: neighbours(statePath), Reserved: reserved}
}
