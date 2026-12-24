package host

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"maps"
	"slices"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/connectors/connectorcmd"
	"github.com/Herrscherd/herrscher/core/health"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type connectorFamily struct {
	name      string
	service   connectors.Service
	commands  *connectorcmd.Commands
	operator  connectorOperator
	reminders *connectors.Reminders
}

type connectorHost struct {
	families map[string]*connectorFamily
}

func connectorServices(partDir string, store *state.State, declared []*contracts.Connector) []connectors.Service {
	services := make([]connectors.Service, 0, len(declared))
	for _, connector := range declared {
		services = append(services, connectorService(partDir, store, connector).WithPeerFamilies(declared))
	}
	return services
}

func newConnectorHost(messages *clitext.Messages, lang languageSource, store *state.State, notices *noticeSlot, services []connectors.Service) *connectorHost {
	host := &connectorHost{families: make(map[string]*connectorFamily, len(services))}
	for index := range services {
		name := services[index].Connector().Family()
		family, err := newConnectorFamily(messages, lang, store, notices, services[index])
		if err != nil {
			slog.Warn("a connector plugin was refused", "family", name, "err", err)
			continue
		}
		host.families[name] = family
	}
	return host
}

func newConnectorFamily(messages *clitext.Messages, lang languageSource, store *state.State, notices *noticeSlot, service connectors.Service) (*connectorFamily, error) {
	name := service.Connector().Family()
	operator := connectorOperator{family: name, notices: notices, ledger: newOperatorPostLedger(service.Catalog().Dir()), messages: messages}
	reminders := connectors.NewReminders()
	commands, err := connectorcmd.New(connectorcmd.Needs{
		Service:    service,
		Enrolment:  connectors.NewEnrolment(service, operator, connectorOwnership{family: name, store: store}),
		Retirement: connectors.NewRetirement(service, reminders, func(instance string) { operator.reminderStuck(sessionNames(store), instance) }),
		Callers:    connectorCallers{store: store},
		Reconnect:  operator.reconnect,
		Messages:   messages,
		Language:   lang,
	})
	if err != nil {
		return nil, err
	}
	return &connectorFamily{name: name, service: service, commands: commands, operator: operator, reminders: reminders}, nil
}

func (c *connectorHost) register(reg *cli.Registry) {
	if c == nil {
		return
	}
	for _, name := range slices.Sorted(maps.Keys(c.families)) {
		if err := reg.Mount(contracts.Native(), c.families[name].commands.Node()); err != nil {
			slog.Warn("a connector plugin was refused", "family", name, "err", err)
			delete(c.families, name)
			continue
		}
		reg.MarkCatalogFamily(name)
	}
}

func (c *connectorHost) commandsOf(path []string) (*connectorcmd.Commands, bool) {
	if c == nil || len(path) == 0 {
		return nil, false
	}
	family, ok := c.families[path[0]]
	if !ok || !family.commands.Owns(path) {
		return nil, false
	}
	return family.commands, true
}

func (c *connectorHost) subject(path []string, input contracts.Input) (string, bool) {
	commands, ok := c.commandsOf(path)
	if !ok {
		return "", false
	}
	return commands.Subject(path, input)
}

func (c *connectorHost) guard(ctx context.Context, session string, path []string, input contracts.Input, args []string) (bool, error) {
	commands, ok := c.commandsOf(path)
	if !ok {
		return false, nil
	}
	err := commands.Guard(ctx, session, path, input, args)
	if refused, proposeOnly := errors.AsType[*connectorcmd.ProposeOnlyError](err); proposeOnly {
		return true, &accessDeniedError{Reason: refused.Reason}
	}
	return true, err
}

func (c *connectorHost) runSyncs(ctx context.Context, log *slog.Logger) {
	if c == nil {
		return
	}
	var running sync.WaitGroup
	for _, family := range c.families {
		running.Go(func() {
			family.service.RunSyncs(ctx, func(instance string, err error) {
				log.Warn("connector sync failed", "family", family.name, "instance", instance, "err", err)
			})
		})
	}
	running.Wait()
}

const syncStopWait = 30 * time.Second

func awaitSyncStop(syncStopped <-chan struct{}, wait time.Duration, hosted *connectorHost) []error {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-syncStopped:
		return nil
	case <-timer.C:
		return hosted.stuckSyncs()
	}
}

func (c *connectorHost) stuckSyncs() []error {
	if c == nil {
		return nil
	}
	var stuck []error
	for _, family := range slices.Sorted(maps.Keys(c.families)) {
		for _, instance := range c.families[family].service.SyncingInstances() {
			stuck = append(stuck, &connectors.SyncStopError{Instance: instance})
		}
	}
	return stuck
}

func (c *connectorHost) withdrawLeft(ctx context.Context, gateways func() []Deps, unreadable, undrawn func(family string)) {
	if c == nil {
		return
	}
	for _, family := range c.families {
		restored, err := family.operator.ledger.withdrawLeft(ctx, gateways(), func() {
			if undrawn != nil {
				undrawn(family.name)
			}
		})
		if err != nil && unreadable != nil {
			unreadable(family.name)
		}
		for idx := range restored {
			family.reminders.Retain(connectors.ReminderKey{Instance: restored[idx].Instance, NoticeID: restored[idx].NoticeID}, family.operator.ledger.withdrawRecord(gateways, restored[idx]))
		}
	}
}

func (o Options) hostedConnectors(families []string, messages *clitext.Messages) []*contracts.Connector {
	reserved := slices.Concat(families, ReservedFamilies())
	refused := warnRefusedConnector(o.Warnings, messages, o.languageSource())
	if o.Connectors == nil {
		return Connectors(o.StatePath, reserved, refused)
	}
	return acceptedConnectors(o.Connectors, o.StatePath, reserved, refused)
}

func warnRefusedConnector(out io.Writer, messages *clitext.Messages, lang languageSource) func(family string, err error) {
	return func(family string, err error) {
		warnCatalog(out, messages, lang, refusedConnectorKey(err), clitext.Params{clitext.ParamFamily: family})
	}
}

type connectorRefusal struct {
	cause error
	key   clitext.Key
}

func connectorRefusals() []connectorRefusal {
	return []connectorRefusal{
		{contracts.ErrMissingResource, clitext.HostWarnRefusedConnector},
		{contracts.ErrInvalidConnectorWord, clitext.HostWarnConnectorWord},
		{contracts.ErrReservedFamily, clitext.HostWarnConnectorReserved},
		{contracts.ErrFamilyTaken, clitext.HostWarnConnectorTaken},
		{connectors.ErrFamilyFile, clitext.HostWarnConnectorFile},
		{connectors.ErrFamilyDir, clitext.HostWarnConnectorDir},
	}
}

func refusedConnectorKey(err error) clitext.Key {
	for _, refusal := range connectorRefusals() {
		if errors.Is(err, refusal.cause) {
			return refusal.key
		}
	}
	return clitext.HostWarnConnectorDeclared
}

// ReservedFamilies names the words no connector can take: the native families, and the words the client reads outside the tree.
func ReservedFamilies() []string {
	return append(clitext.CommandFamilies(), "bridge", "help", "install", "plugin-host", "serve", "update", "version")
}

func (c *connectorHost) probes() []health.Probe {
	if c == nil {
		return nil
	}
	probes := make([]health.Probe, 0, len(c.families))
	for _, family := range slices.Sorted(maps.Keys(c.families)) {
		probes = append(probes, connectorProbe(c.families[family].service))
	}
	return probes
}

func connectorProbe(service connectors.Service) health.Probe {
	name := service.Catalog().Family() + health.ConnectorSuffix
	return health.Probe{
		Check: health.Check{Group: health.GroupCore, Name: name, Facts: health.Facts{Connector: &health.Connector{Name: name}}},
		Run: func(ctx context.Context, _ bool) (contracts.ProbeReport, health.Facts) {
			connected, err := service.Catalog().Load()
			if err != nil {
				detail := contracts.Notice{Code: contracts.CodeUnexpected, Args: []contracts.Arg{contracts.Text("Detail", err.Error())}}
				return contracts.ProbeReport{State: contracts.HealthDegraded, Detail: detail}, health.Facts{Connector: &health.Connector{Name: name}}
			}
			facts := &health.Connector{Name: name, Count: len(connected)}
			tool, drives, err := service.Tool(ctx)
			if !drives {
				return contracts.ProbeReport{State: contracts.HealthOK}, health.Facts{Connector: facts}
			}
			facts.Command = tool.Command
			if err != nil || tool.Version == "" {
				facts.Remedy = tool.Remedy
				level := contracts.HealthOK
				if len(connected) > 0 {
					level = contracts.HealthDegraded
				}
				return contracts.ProbeReport{State: level}, health.Facts{Connector: facts}
			}
			facts.Version = tool.Version
			return contracts.ProbeReport{State: contracts.HealthOK}, health.Facts{Connector: facts}
		},
	}
}

func (c *connectorHost) familyNames() []string {
	if c == nil {
		return nil
	}
	return slices.Sorted(maps.Keys(c.families))
}
