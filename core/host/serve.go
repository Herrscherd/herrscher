package host

import (
	"context"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/forgecreds"
	"github.com/Herrscherd/herrscher/core/internal/atomicfile"
	"github.com/Herrscherd/herrscher/core/internal/health"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/keyproxy"
	"github.com/Herrscherd/herrscher/core/outbox"
	"github.com/Herrscherd/herrscher/core/service"
)

type serviceUpdater struct {
	cfg      service.Config
	st       *state.State
	messages *clitext.Messages
	lang     languageSource
}

const buildTimeout = 5 * time.Minute

func (u serviceUpdater) Build(ctx context.Context, pull bool) (string, error) {
	lang := clitext.CallerLanguage(ctx, u.lang)
	src := u.st.SourceDir()
	if src == "" {
		return "", errSourceNotSet
	}
	ctx, cancel := context.WithTimeout(ctx, buildTimeout)
	defer cancel()
	if pull {
		if err := service.Pull(ctx, u.messages, lang, src); err != nil {
			return "", err
		}
	}
	if err := service.Build(ctx, u.messages, lang, src, u.cfg.BinPath); err != nil {
		return "", err
	}
	if err := service.Smoke(ctx, u.messages, lang, u.cfg.BinPath); err != nil {
		return "", err
	}
	return service.SourceVersion(ctx, src), nil
}

func (u serviceUpdater) Restart(ctx context.Context) error {
	return service.RestartDetached(ctx, u.messages, u.cfg)
}

// Deps is the channel the daemon drives. It is the neutral contracts.GatewaySet
// the registry produces, so serve carries no platform-specific imports and works
// with any gateway plugin.
type Deps = contracts.GatewaySet

// Options holds the parsed flags for the serve daemon.
type Options struct {
	Forge           *forgecreds.Credentials
	StatePath       string
	Runtime         runtimedir.Layout
	Language        i18n.Language
	Warnings        io.Writer
	DefaultLanguage i18n.Language
	live            *operatorLanguage
	health          *healthSource
	usage           *usageSource
	Models          *ModelDiscovery
	DefaultCmd      string
	HealthAddr      string
	StatusChannel   string

	CompactPercent *int
	CompactStack   []string
	ContextLimits  map[string]int

	// Instance is the explicit per-daemon namespace (-instance flag, then
	// HERRSCHER_INSTANCE_ID, then "instance" in config.json) with where it was
	// read. Once the state holds an id, that id wins, and a different value
	// here, or a different id derived from the owner, refuses the start. On a
	// state without one, an empty value takes the id from the owner, else serve
	// generates one at its first start.
	Instance IDSetting

	// InstanceFlag marks a caller that takes the -instance flag, so an instance id mismatch may offer it.
	InstanceFlag bool

	// OwnsState marks an operator registry built under the state lock, standing in for serve: it migrates an outdated state and picks and writes the instance id as serve does.
	OwnsState bool

	// LeavesMigrationToServe marks a registry that owns the state but refuses an outdated one, so only serve, which loads the gateway settings, migrates it.
	LeavesMigrationToServe bool

	// Declarative config.json defaults. Owner is the per-daemon instance-id
	// fallback (env HERRSCHER_OWNER_ID takes precedence, resolved by the caller)
	// with where it was read.
	// Home, Workspace and Source seed state in-memory only if unset, so a live
	// /set always wins (see state.ApplyDefaults).
	Owner     IDSetting
	Home      *HomeRef
	Workspace string
	Source    string

	// RemoteCategories lists plugin categories served out-of-process; RunHub
	// spawns and supervises a plugin-host child per entry. Empty => all in-proc.
	RemoteCategories map[contracts.Category]bool

	// ForegroundBound is true when a foreground (TUI) gateway is bound to the
	// process. Set by the caller (serve.go runServe) where fg != nil is computed.
	ForegroundBound bool

	// DefaultGateways is the primary gateway set a new session binds to when it
	// names none. The caller derives it from the built gateways (the concrete
	// platform kinds), so the manager package never names a gateway itself.
	DefaultGateways []string

	// UnbuiltGateways are the configured gateway kinds that did not build; a format migration that would bind a
	// session to the gateways at hand refuses while one is missing.
	UnbuiltGateways []string

	// GatewayFailures are the reasons the configured gateways did not build, shown with a refusal they explain.
	GatewayFailures []string

	// GatewayKinds are the gateway kinds this build registers, built or not: the kinds session gateways accepts.
	GatewayKinds []string

	// ContributedCommands are the plugin verbs to graft onto the daemon's
	// registry, already namespaced by CollectCommands. The caller collects them
	// because only the composition root still holds the unwrapped gateways; by
	// the time a set reaches here it has been decorated and no longer answers to
	// CommandSource.
	ContributedCommands []contracts.Cmd

	// HostCommands are verbs the composition root declares for the daemon itself, decided by roles like the core ones.
	HostCommands []contracts.Cmd

	// ConfigPath is the config.json the daemon was started with, the one `config set` edits. Empty means the default path.
	ConfigPath string
}

// HomeRef is the seed home channel from config.json: a channel id and its kind
// ("category" | "forum"). Kept platform-neutral so the caller need not import the
// internal state package.
type HomeRef struct {
	ID   string
	Type string
}

// StoredOperatorLanguage returns the operator language set with /set lang in the state file at statePath, "" when none is.
func StoredOperatorLanguage(statePath string) (string, error) {
	persisted, err := state.ReadState(statePath)
	if err != nil {
		return "", err
	}
	return persisted.OperatorLang, nil
}

// OutboxRoot returns the absolute directory of the turn outboxes, next to the state
// file at statePath, or next to the default state file when statePath is empty.
func OutboxRoot(statePath string) (string, error) {
	if statePath == "" {
		statePath = DefaultStatePath()
	}
	return outbox.Root(statePath)
}

// DefaultStatePath returns the default path to the daemon state file.
func DefaultStatePath() string {
	if d := envx.Get("STATE_DIR"); d != "" {
		return filepath.Join(d, "state.json")
	}
	home, homeErr := os.UserHomeDir()
	logCleanup(homeErr)
	return filepath.Join(home, ".config", "herrscher", "state.json")
}

func (options Options) operatorLanguage() i18n.Language {
	return options.languageSource()()
}

func claimInstance(ctx context.Context, messages *hostMessages, layout runtimedir.Layout, instID string) (func(), error) {
	release, err := lockInstance(messages, layout, instID)
	if err != nil {
		return nil, err
	}
	if takenErr := refuseTakenInstance(ctx, messages, layout, instID); takenErr != nil {
		release()
		return nil, takenErr
	}
	return release, nil
}

func prepareTurnOutboxes(log *slog.Logger, sessions *sessionTable, statePath string) error {
	outboxRoot, err := OutboxRoot(statePath)
	if err != nil {
		return wrapHost(sessions.messages, err, "serve.outbox", nil)
	}
	sessions.outboxRoot = outboxRoot
	if purgeErr := outbox.Purge(outboxRoot, time.Now()); purgeErr != nil {
		log.Warn("stale turn outboxes not purged", "err", purgeErr)
	}
	return nil
}

type bridgeDrainer interface {
	DrainBridges() error
}

func awaitHubStop(ctx context.Context, runningHub *hub, drainer bridgeDrainer, liveStopped, sockets <-chan struct{}, log *slog.Logger) error {
	<-ctx.Done()
	<-liveStopped
	if err := drainer.DrainBridges(); err != nil {
		log.Warn("bridge processes still stopping at shutdown", "err", err)
	}
	<-sockets
	if err := runningHub.closeAndRemoveSockets(); err != nil {
		log.Warn("socket files of this instance not removed", "err", err)
	}
	return ctx.Err()
}

// CloseKeyProxy closes the key proxy when keys is set and logs a failed close.
func CloseKeyProxy(ctx context.Context, log *slog.Logger, keys *keyproxy.Proxy) {
	if keys == nil {
		return
	}
	if err := keys.Close(ctx); err != nil {
		log.Warn("key proxy did not close cleanly", "err", err)
	}
}

func loadHubState(ctx context.Context, messages *hostMessages, announcer stateAnnouncer, opts Options) (*state.State, instanceClaim, error) {
	logCleanup(atomicfile.Sweep(opts.StatePath))
	store, err := state.LoadState(opts.StatePath)
	if err != nil {
		return nil, instanceClaim{}, err
	}
	claim, err := migrateHubStateClaimed(ctx, messages, announcer, store, hubMigrationInputs(ctx, messages, opts))
	if err != nil {
		return nil, instanceClaim{}, err
	}
	sweepTranscriptStaging(filepath.Dir(opts.StatePath))
	applyHubDefaults(store, opts)
	return store, claim, nil
}

func hubMigrationInputs(ctx context.Context, messages *hostMessages, opts Options) migrationInputs {
	return migrationInputs{
		ids:             opts.idRequest(),
		defaultGateways: opts.DefaultGateways,
		unbuiltGateways: channelKinds(opts.UnbuiltGateways),
		gatewayFailures: opts.GatewayFailures,
		rebindKinds:     channelKinds(opts.GatewayKinds),
		configWorkspace: opts.Workspace,
		forge:           forgeCredentials(opts.Forge),
		claim: func(instID string) (func(), error) {
			return claimInstance(ctx, messages, opts.Runtime, instID)
		},
	}
}

func applyHubDefaults(store *state.State, opts Options) {
	var home *state.HomeRef
	if opts.Home != nil {
		home = &state.HomeRef{ID: opts.Home.ID, Type: opts.Home.Type}
	}
	store.ApplyDefaults(home, opts.Workspace, opts.Source)
	seedTerminalHome(store, opts.ForegroundBound)
}

func newHubSupervisor(ctx context.Context, self string, layout RuntimeLayout, sshVersion *runner.SSHVersion, base *slog.Logger, host *health.Health, partDir, statePath string) *supervisor.Supervisor {
	sup := supervisor.NewSupervisor(ctx, self, layout, sshVersion)
	sup.SetStatePath(statePath)
	sup.SetLogger(base)
	sup.SetMetrics(host.Metrics())
	sup.SetAgentsRoot(filepath.Join(partDir, "agents"))
	return sup
}

func hubBridgeEnv(specs []cli.Spec, kinds map[string]bool, selfToolsBytes int, selfToolsExposure string, contextDelta bool) []string {
	bridgeEnv := append(GatewayEnvPairs(), AnnounceKeyEnvPairs()...)
	if pair := CapabilityEnvPair(specs, func(family string) bool { return kinds[family] }); pair != "" {
		bridgeEnv = append(bridgeEnv, pair)
	}
	if selfToolsBytes > 0 {
		bridgeEnv = append(bridgeEnv, EnvSelfToolsBytes+"="+strconv.Itoa(selfToolsBytes), EnvSelfToolsExpose+"="+selfToolsExposure)
	}
	if contextDelta {
		bridgeEnv = append(bridgeEnv, EnvContextDelta+"=1")
	}
	return bridgeEnv
}

func wireCoordination(hubCore *hub, deps hostDeps, st *state.State, sessions *sessionTable) *coordinator {
	coord := newCoordinator(hubCore.messages, hubCore, deps.agents, deps.wt, st, hubCore, sessions.Seed)
	hubCore.coordinator = coord
	deps.seedCoord.coord = coord
	return coord
}

func serveHubSockets(ctx context.Context, layout runtimedir.Layout, instID string, hubCore *hub) (<-chan struct{}, error) {
	events := newJournaledEventSocket(hubCore.eventJournal())
	eventsListener, err := openSocket(ctx, hubCore.messages, layout, EventsSocketPathIn(layout, instID))
	if err != nil {
		return nil, err
	}
	commandsListener, err := openSocket(ctx, hubCore.messages, layout, CommandSocketPathIn(layout, instID))
	if err != nil {
		closeRead(eventsListener)
		return nil, err
	}
	hubCore.eventPublisher = events.Publish
	hubCore.eventSocket = events
	hubCore.sessions.notices.bind(events.Publish)
	eventsReleased := acceptEvents(ctx, eventsListener, events)
	commandsReleased := acceptCommands(ctx, commandsListener, hubCore.operatorCommands(), defaultCommandReadTimeout, hubCore.teardownGrace, hubCore.warnCommandHandlerOverrun).released
	return allReleased(eventsReleased, commandsReleased), nil
}

func allReleased(released ...<-chan struct{}) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		for _, ch := range released {
			<-ch
		}
		close(done)
	}()
	return done
}

func bindSessionControl(gws []Deps, hubCore *hub) {
	for _, g := range gws {
		if rcv, ok := g.Gateway.(contracts.SessionControlReceiver); ok {
			rcv.BindSessionControl(hubCore)
		}
	}
}

func logCompiledPlugins(log *slog.Logger) {
	plugins := contracts.Default.Plugins()
	for idx := range plugins {
		p := plugins[idx]
		log.Info("plugin compiled in", "kind", p.Manifest.Kind, "category", p.Manifest.Category, keyStatus, p.Manifest.Status)
	}
}

func startHubProbes(ctx context.Context, messages *hostMessages, gws []Deps, options Options, store *state.State, monitor *health.Health, instID string) {
	if options.HealthAddr != "" {
		go serveHealth(ctx, options.HealthAddr, monitor, messages, options.languageSource(), options.Warnings)
	}
	if pr := firstProber(gws); pr != nil {
		go pingLoop(ctx, pr, monitor)
	}
	if options.StatusChannel != "" {
		if cr := firstReader(gws); cr != nil {
			go statusLoop(ctx, cr, options.StatusChannel, store, monitor, instID)
		}
	}
}

func seedTerminalHome(hostState *state.State, hasForeground bool) {
	if !hasForeground || hostState.Home.ID != "" {
		return
	}
	logCleanup(hostState.SetHome(state.HomeRef{ID: homeTerminalID, Type: kindTerminal}))
}

func startRemotePluginHosts(ctx context.Context, self string, remote map[contracts.Category]bool, log *slog.Logger) {
	base := log.With("component", "plugin-host")
	for category := range remote {
		if !SupportedRemoteCategory(category) {
			base.Warn("remote category not yet supported; staying in-process", "category", category)
			continue
		}
		startRemotePluginHost(ctx, self, category, base.With("category", string(category)))
	}
}

func startRemotePluginHost(ctx context.Context, self string, cat contracts.Category, log *slog.Logger) {
	go func() {
		backoff := obs.RestartBackoff()
		for ctx.Err() == nil {
			cmd := exec.CommandContext(ctx, self, "plugin-host", "--category", string(cat), "--instance", string(cat)+"-0")
			if url := os.Getenv("HERRSCHER_NATS"); url != "" {
				cmd.Args = append(cmd.Args, "--nats", url)
			}
			cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
			cmd.Env = append(os.Environ(), AnnounceKeyEnvPairs()...)
			start := time.Now()
			logCleanup(cmd.Run())
			if ctx.Err() != nil {
				return
			}
			delay := backoff.Next(time.Since(start))
			log.Warn("plugin-host exited, restarting", "delay", delay)
			select {
			case <-ctx.Done():
				return
			case <-time.After(delay):
			}
		}
	}()
}

func firstProber(gws []Deps) contracts.Prober {
	for _, dep := range gws {
		if dep.Prober != nil {
			return dep.Prober
		}
	}
	return nil
}

func firstAdmin(gws []Deps) contracts.ChannelAdmin {
	for _, dep := range gws {
		if dep.Admin != nil {
			return dep.Admin
		}
	}
	return nil
}

func adminForHome(gws []Deps, home state.HomeRef) contracts.ChannelAdmin {
	if gateway, ok := gatewayForHome(gws, home); ok {
		return gateway.Admin
	}
	return firstAdmin(gws)
}

func gatewayForHome(gws []Deps, home state.HomeRef) (Deps, bool) {
	wantTerminal := home.Type == kindTerminal
	for _, dep := range gws {
		if dep.Admin == nil || dep.Gateway == nil {
			continue
		}
		if (dep.Gateway.Manifest().Kind == kindTerminal) == wantTerminal {
			return dep, true
		}
	}
	return Deps{}, false
}

func terminalAdmin(gws []Deps) contracts.ChannelAdmin {
	for _, dep := range gws {
		if dep.Admin == nil || dep.Gateway == nil {
			continue
		}
		if dep.Gateway.Manifest().Kind == kindTerminal {
			return dep.Admin
		}
	}
	return nil
}

func firstReader(gws []Deps) contracts.ChannelReader {
	for _, dep := range gws {
		if dep.Reader != nil {
			return dep.Reader
		}
	}
	return nil
}

func kindsOf(all []Deps) []string {
	out := make([]string, 0, len(all))
	for _, dep := range all {
		if dep.Gateway != nil {
			out = append(out, dep.Gateway.Manifest().Kind)
		}
	}
	return out
}

func nonTerminalKinds(all []Deps) []string {
	return channelKinds(kindsOf(all))
}

func channelKinds(kinds []string) []string {
	var out []string
	for _, kind := range kinds {
		if kind != kindTerminal {
			out = append(out, kind)
		}
	}
	return out
}

func boundGateways(all []Deps, kinds []string) []Deps {
	want := make(map[string]bool)
	for _, k := range kinds {
		want[k] = true
	}
	var out []Deps
	for _, dep := range all {
		if dep.Gateway != nil && want[dep.Gateway.Manifest().Kind] {
			out = append(out, dep)
		}
	}
	return out
}
