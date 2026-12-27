package host

import (
	"io"
	"path/filepath"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorcmd"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/connection/hosted"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/connectionview"
)

type connectorWiring struct {
	messages *clitext.Messages
	lang     languageSource
	store    *state.State
	notices  *noticeSlot
}

type hostedConnectors struct {
	families *hosted.Families
	commands *connectorcmd.Mounted
}

func (w connectorWiring) mount(reg *cli.Registry, services []connectors.Service) hostedConnectors {
	built := make([]*hosted.Family, 0, len(services))
	needs := make([]connectorcmd.Needs, 0, len(services))
	for index := range services {
		family := w.family(services[index])
		built = append(built, family)
		needs = append(needs, w.commandNeeds(family))
	}
	commands := connectorcmd.Mount(reg, needs)
	refused := func(family *hosted.Family) bool { return !commands.Has(family.Name()) }
	return hostedConnectors{families: hosted.NewFamilies(slices.DeleteFunc(built, refused)), commands: commands}
}

func (w connectorWiring) family(service connectors.Service) *hosted.Family {
	return hosted.NewFamily(hosted.Needs{
		Service:     service,
		Voice:       connectorVoice{notices: w.notices},
		Posts:       connectorPosts{notices: w.notices, ledger: operatorLedgerIn(service.Catalog().Dir())},
		Reminders:   connectors.NewReminders(),
		Sessions:    func() []string { return sessionNames(w.store) },
		Texts:       w.messages.External,
		TerminalAdd: connectorcmd.TerminalAdd,
	})
}

func (w connectorWiring) commandNeeds(family *hosted.Family) connectorcmd.Needs {
	return connectorcmd.Needs{
		Service:    family.Service(),
		Enrolment:  family.Enrolment(connectionview.Ownership{Family: family.Name(), Store: w.store}),
		Retirement: family.Retirement(),
		Callers:    connectionview.ConnectorCallers{Store: w.store},
		Reconnect:  family.Reconnect,
		Messages:   w.messages,
		Language:   w.lang,
	}
}

func connectorServices(partDir string, store *state.State, declared []*contracts.Connector) []connectors.Service {
	services := make([]connectors.Service, 0, len(declared))
	for _, connector := range declared {
		services = append(services, connectorService(partDir, store, connector).WithPeerFamilies(declared))
	}
	return services
}

func connectorService(partDir string, store *state.State, connector *contracts.Connector) connectors.Service {
	catalog := connectors.Open(partDir, connector.Family())
	service := connectors.NewService(catalog, connector).Protecting(agent.ControlPaths())
	if store == nil {
		return service
	}
	return service.Tracking(connectionview.Sessions{Store: store}).Planned(connectionview.Agenda{Store: store})
}

func (o Options) acceptedConnectors(families []string, messages *clitext.Messages) []*contracts.Connector {
	declared := o.Connectors
	if declared == nil {
		declared = pluginConnectors()
	}
	reserved := slices.Concat(families, connectorcmd.ReservedFamilies())
	return hosted.Accept(declared, connectorGround(o.StatePath, reserved), warnRefusedConnector(o.Warnings, messages, o.languageSource()))
}

func connectorGround(statePath string, reserved []string) hosted.Ground {
	return hosted.Ground{Dir: filepath.Dir(statePath), Neighbours: stateNeighbours(statePath), Reserved: reserved}
}

func pluginConnectors() []*contracts.Connector {
	plugins := contracts.Default.Connectors()
	declared := make([]*contracts.Connector, 0, len(plugins))
	for index := range plugins {
		if plugins[index].Connector != nil {
			declared = append(declared, plugins[index].Connector)
		}
	}
	return declared
}

func warnRefusedConnector(out io.Writer, messages *clitext.Messages, lang languageSource) func(family string, err error) {
	return func(family string, err error) {
		warnCatalog(out, messages, lang, hosted.RefusalKey(err), clitext.Params{clitext.ParamFamily: family})
	}
}
