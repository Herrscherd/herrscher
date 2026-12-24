package host

import (
	"log/slog"
	"path/filepath"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

// Connectors returns the connectors of the plugins compiled in that the host
// accepts: each passes its declaration check, and its family is a connector
// word, none of the families in reserved, and none of an earlier connector. A
// refused connector is logged and left out.
func Connectors(statePath string, reserved []string, refused func(family string, err error)) []*contracts.Connector {
	plugins := contracts.Default.Connectors()
	declared := make([]*contracts.Connector, 0, len(plugins))
	for index := range plugins {
		if plugins[index].Connector != nil {
			declared = append(declared, plugins[index].Connector)
		}
	}
	return acceptedConnectors(declared, statePath, reserved, refused)
}

func acceptedConnectors(declared []*contracts.Connector, statePath string, reserved []string, refused func(family string, err error)) []*contracts.Connector {
	neighbours := stateNeighbours(statePath)
	accepted := make([]*contracts.Connector, 0, len(declared))
	families := make([]string, 0, len(declared))
	for _, connector := range declared {
		err := connector.Validate()
		if err == nil {
			err = contracts.ValidateFamily(connector.Family(), reserved, families)
		}
		if err == nil {
			err = connectors.CheckFamilyFiles(connector.Family())
		}
		if err == nil {
			err = connectors.CheckFamilyDir(filepath.Dir(statePath), connector.Family(), neighbours)
		}
		if err != nil {
			slog.Warn("a connector plugin was refused", "family", connector.Family(), "err", err)
			refused(connector.Family(), err)
			continue
		}
		accepted = append(accepted, connector)
		families = append(families, connector.Family())
	}
	return accepted
}

func connectorService(partDir string, store *state.State, connector *contracts.Connector) connectors.Service {
	catalog := connectors.Open(partDir, connector.Family())
	service := connectors.NewService(catalog, connector).Protecting(agent.ControlPaths())
	if store == nil {
		return service
	}
	return service.Tracking(stateDirectory{store: store}).Planned(scheduleAgenda{store: store})
}
