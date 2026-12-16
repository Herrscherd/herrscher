package host

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/health"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type connectorHost struct {
	families map[string]*connectorVerbs
}

func newConnectorHost(hosts *hostMessages, cliMessages *clitext.Messages, lang languageSource, store *state.State, partDir string, notices *noticeSlot, declared []*contracts.Connector) *connectorHost {
	host := &connectorHost{families: make(map[string]*connectorVerbs, len(declared))}
	for _, connector := range declared {
		verbs := newConnectorVerbs(hosts, cliMessages, lang, store, partDir, notices, connector)
		verbs.bindPeers(declared)
		host.families[connector.Family()] = verbs
	}
	return host
}

func (c *connectorHost) register(reg *cli.Registry) error {
	if c == nil {
		return nil
	}
	var failures []error
	for _, family := range slices.Sorted(maps.Keys(c.families)) {
		verbs := c.families[family]
		commands, err := verbs.commands()
		if err != nil {
			slog.Warn("a connector plugin was refused", "family", family, "err", err)
			failures = append(failures, err)
			continue
		}
		if err := freeVerbs(reg, commands); err != nil {
			slog.Warn("a connector plugin was refused", "family", family, "err", err)
			delete(c.families, family)
			continue
		}
		var declared cli.Declared
		declared.Extend(commands)
		if err := declared.AddTo(reg); err != nil {
			slog.Warn("a connector plugin was refused", "family", family, "err", err)
			delete(c.families, family)
			continue
		}
		for index := range commands {
			if verbs.selfTool(commands[index].Path) {
				reg.MarkTool(commands[index].Path)
			}
		}
	}
	return errors.Join(failures...)
}

func freeVerbs(reg *cli.Registry, commands []contracts.Cmd) error {
	seen := make(map[string]bool, len(commands))
	for index := range commands {
		command := &commands[index]
		verb := strings.Join(command.Path, " ")
		path, _, taken := reg.Resolve(command.Path)
		_, overlaps := reg.Overlap(command.Path)
		if seen[verb] || overlaps || (taken && slices.Equal(path, command.Path)) {
			return &verbTakenError{Verb: verb}
		}
		seen[verb] = true
	}
	return nil
}

type verbTakenError struct {
	Verb string
}

func (e *verbTakenError) Error() string { return "the verb " + e.Verb + " is declared twice" }

func (v *connectorVerbs) selfTool(path []string) bool {
	if spec, ok := v.operationOf(path); ok {
		return spec.Effect == contracts.EffectRead
	}
	verb, ok := v.hostVerb(path)
	return ok && (verb == verbList || verb == verbLog || verb == verbPropose)
}

func (c *connectorHost) of(path []string) (*connectorVerbs, bool) {
	if c == nil || len(path) == 0 {
		return nil, false
	}
	verbs, ok := c.families[path[0]]
	if !ok {
		return nil, false
	}
	_, operation := verbs.operationOf(path)
	_, hosted := verbs.hostVerb(path)
	return verbs, operation || hosted
}

func (c *connectorHost) class(path []string) authz.ConnectorClass {
	verbs, ok := c.of(path)
	if !ok {
		return authz.NotConnector
	}
	return verbs.class(path)
}

func (c *connectorHost) subject(path []string, input contracts.Input) (string, bool) {
	verbs, ok := c.of(path)
	if !ok {
		return "", false
	}
	return verbs.subject(path, input)
}

func (c *connectorHost) isAdd(args []string) bool {
	if len(args) < familyVerbWords {
		return false
	}
	path := args[:familyVerbWords]
	verbs, ok := c.of(path)
	if !ok {
		return false
	}
	verb, hosted := verbs.hostVerb(path)
	return hosted && verb == verbAdd
}

func (c *connectorHost) runSyncs(ctx context.Context, log *slog.Logger) {
	if c == nil {
		return
	}
	var running sync.WaitGroup
	for _, verbs := range c.families {
		running.Go(func() {
			verbs.service.RunSyncs(ctx, func(instance string, err error) {
				log.Warn("connector sync failed", "family", verbs.family, "instance", instance, "err", err)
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
	for _, verbs := range c.families {
		family := verbs.family
		restored, err := verbs.ledger.withdrawLeft(ctx, gateways(), func() {
			if undrawn != nil {
				undrawn(family)
			}
		})
		if err != nil && unreadable != nil {
			unreadable(family)
		}
		for idx := range restored {
			verbs.retained.keep(noticeKey{instance: restored[idx].Instance, id: restored[idx].NoticeID}, verbs.ledger.withdrawRecord(gateways, restored[idx]))
		}
	}
}

func (o Options) hostedConnectors(families []string, cliMessages *clitext.Messages) []*contracts.Connector {
	reserved := slices.Concat(families, clientFamilies())
	refused := warnRefusedConnector(o.Warnings, cliMessages, o.languageSource())
	if o.Connectors == nil {
		return Connectors(o.StatePath, reserved, refused)
	}
	return acceptedConnectors(o.Connectors, o.StatePath, reserved, refused)
}

func warnRefusedConnector(out io.Writer, cliMessages *clitext.Messages, lang languageSource) func(family string, err error) {
	return func(family string, err error) {
		warnCatalog(out, cliMessages, lang, refusedConnectorKey(err), clitext.Params{clitext.ParamFamily: family})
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

func clientFamilies() []string {
	return []string{
		"account", "agent", "bridge", "commands", "condense", "config", "connect", "device",
		"help", "health", "host", "install", "mcp", "memory", "models", "plugin", "plugin-host", "proxy", "routes",
		"schedule", "serve", "service", "settings", "setup", "skill", "ui", "update", "usage", "version", "whoami", "worktree",
	}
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

// TerminalConnectors returns the connectors the operator's terminal reaches:
// those of the plugins compiled in whose family names no verb of the client.
func TerminalConnectors() []*contracts.Connector {
	return Connectors(DefaultStatePath(), clientFamilies(), func(string, error) {})
}

// ConnectorTerminalService is the service of connector on the catalogue
// beside the state at statePath, as the operator's terminal reaches it.
func ConnectorTerminalService(statePath string, connector *contracts.Connector) connectors.Service {
	return connectorService(filepath.Dir(statePath), nil, connector)
}

// ConnectorTerminalWrite runs write under the connection identifier lock, after the identifier is rechecked.
type ConnectorTerminalWrite func(write func() error) error

// ConnectorTerminalAdd refuses name when a catalogue instance or a declared connection holds it, then runs add, which records through its commit argument.
func ConnectorTerminalAdd(ctx context.Context, messages *Messages, statePath string, connector *contracts.Connector, name contracts.ConnectorName, add func(commit ConnectorTerminalWrite) error) error {
	if err := checkTerminalAdd(ctx, messages, statePath, connector, name); err != nil {
		return err
	}
	return add(func(write func() error) error {
		return commitTerminalAdd(ctx, messages, statePath, connector, name, write)
	})
}

// ConnectorTerminalSignIn runs the interactive sign in of instance and records what it yields through commit, and when commit refuses, forgets the files the sign in left.
func ConnectorTerminalSignIn(ctx context.Context, service connectors.Service, instance connectors.Instance, run contracts.SignInRun, commit ConnectorTerminalWrite) error {
	return service.SignInRecorded(ctx, instance, run, commit)
}

// ConnectorTerminalOAuth runs the browser sign in of instance and records its tokens and instance through commit, under the connection identifier lock.
func ConnectorTerminalOAuth(ctx context.Context, service connectors.Service, instance connectors.Instance, link func(string), pages connectors.OAuthPages, commit ConnectorTerminalWrite) error {
	return service.ConnectOAuth(ctx, instance, link, pages, commit)
}

func commitTerminalAdd(ctx context.Context, messages *Messages, statePath string, connector *contracts.Connector, name contracts.ConnectorName, write func() error) error {
	unlock, lockErr := lockConnectionIDs(ctx, statePath)
	if lockErr != nil {
		return lockErr
	}
	defer unlock()
	if err := recheckTerminalAdd(messages, statePath, connector, name); err != nil {
		return err
	}
	return write()
}

func recheckTerminalAdd(messages *Messages, statePath string, connector *contracts.Connector, name contracts.ConnectorName) error {
	_, findErr := ConnectorTerminalService(statePath, connector).Catalog().Find(name.String())
	if findErr == nil {
		return &connectors.ExistsError{Family: connector.Family()}
	}
	if _, missing := errors.AsType[*connectors.NotFoundError](findErr); !missing {
		return findErr
	}
	return checkDeclaredConnection(messages, statePath, connector, name)
}

func checkTerminalAdd(ctx context.Context, messages *Messages, statePath string, connector *contracts.Connector, name contracts.ConnectorName) error {
	if err := ConnectorTerminalService(statePath, connector).Free(ctx, name); err != nil {
		return err
	}
	return checkDeclaredConnection(messages, statePath, connector, name)
}

func checkDeclaredConnection(messages *Messages, statePath string, connector *contracts.Connector, name contracts.ConnectorName) error {
	store, err := state.ReadState(statePath)
	if err != nil {
		return err
	}
	connID := connectorConnectionID(connector.Family(), name.String())
	return connectionStoreError(messages.owner, store.CheckNewConnection(connID, state.LocalPersonID), connID)
}

func (c *connectorHost) notASessionArg(path []string, param string) bool {
	verbs, ok := c.of(path)
	if !ok {
		return false
	}
	verb, hosted := verbs.hostVerb(path)
	switch {
	case !hosted:
		return false
	case verb == verbAdd:
		return param == paramName
	case verb == verbLog, verb == verbPrune:
		return param == paramSession
	}
	return false
}

func (c *connectorHost) familyNames() []string {
	if c == nil {
		return nil
	}
	return slices.Sorted(maps.Keys(c.families))
}
