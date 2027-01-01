package host

import (
	"io"
	"slices"

	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorcmd"
	"github.com/Herrscherd/herrscher/core/internal/connection/hosted"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/connectionview"
)

type connectorWiring struct {
	messages *clitext.Messages
	lang     languageSource
	store    *state.State
	line     operatorLine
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
		Voice:       w.line,
		Posts:       connectorPosts{line: w.line, ledger: operatorLedgerIn(service.Catalog().Dir()), cut: gatewayCutOf(w.store)},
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

func (options Options) acceptedConnectors(messages *clitext.Messages) []*connector.Connector {
	declared := options.Connectors
	if declared == nil {
		declared = hosted.Declared(plugin.Default.Connectors())
	}
	return hosted.Accept(declared, connectionview.Ground(options.StatePath, connectorcmd.ReservedFamilies()), warnRefusedConnector(options.Warnings, messages, options.languageSource()))
}

func warnRefusedConnector(out io.Writer, messages *clitext.Messages, lang languageSource) func(family string, err error) {
	return func(family string, err error) {
		warnCatalog(out, messages, lang, hosted.RefusalKey(err), clitext.Params{clitext.ParamFamily: family})
	}
}
