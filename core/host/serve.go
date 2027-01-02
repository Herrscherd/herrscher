package host

import (
	"cmp"
	"context"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/connector"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/agentlaunch"
	"github.com/Herrscherd/herrscher/core/agenttools"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/daemonlock"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/instance"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/daemonsocket"
	"github.com/Herrscherd/herrscher/core/internal/devicelink"
	"github.com/Herrscherd/herrscher/core/internal/devices/devicescmd"
	"github.com/Herrscherd/herrscher/core/internal/health"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/usagefeed"
	"github.com/Herrscherd/herrscher/core/keyproxy"
	"github.com/Herrscherd/herrscher/core/memorylink"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/outbox"
	"github.com/Herrscherd/herrscher/core/plugincmd"
	"github.com/Herrscherd/herrscher/core/startupsecret"
	"github.com/Herrscherd/herrscher/core/statedir"
	"github.com/Herrscherd/herrscher/core/usage"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

// Deps is the channel the daemon drives. It is the neutral plugin.GatewaySet
// the registry produces, so serve carries no platform-specific imports and works
// with any gateway plugin.
type Deps = plugin.GatewaySet

// Options holds the parsed flags for the serve daemon.
type Options struct {
	LiveGateways    func() []Deps
	StatePath       string
	Runtime         runtimedir.Layout
	Language        i18n.Language
	Warnings        io.Writer
	DefaultLanguage i18n.Language
	live            *operatorLanguage
	deviceAccess    *devicelink.Access
	announcer       devicescmd.Announcer
	sshVersion      *runner.SSHVersion
	usage           *usage.Reporter
	ledger          usage.Ledger
	keys            *keyproxy.Proxy
	fallback        *usagefeed.Fallback
	workspaces      agent.Workspaces
	gatewayKinds    []string
	pluginWrites    config.PluginWrites
	sessionSocket   string
	Models          *modelcatalog.Discovery
	Prices          *usage.PriceSource
	DefaultCmd      string
	HealthAddr      string
	StatusChannel   string

	CompactPercent *int
	CompactStack   []string
	ContextLimits  map[string]int

	Instance instance.Request

	OwnsState bool

	// Declarative config.json defaults: Home, Workspace and Source seed state in-memory only if unset, so a live
	// /set always wins (see state.ApplyDefaults).
	Home      *HomeRef
	Workspace string
	Source    string

	// RemoteMemory is the memory that runs in a process of its own, a plugin-host child
	// that RunHub spawns and supervises. Nil opens the memory in this process.
	RemoteMemory *memorylink.Remote

	MemoryInstance string

	// DefaultGateways is the primary gateway set a new session binds to when it
	// names none. The caller derives it from the built gateways (the concrete
	// platform kinds), so the manager package never names a gateway itself.
	DefaultGateways []string

	InstallableGateways []InstallableGateway

	// GatewayCommands is what plugincmd.Collect read from the gateways before the root wrapped them.
	GatewayCommands plugincmd.Collected

	// Connectors are the connectors the daemon hosts. Nil hosts every connector
	// the build registers that passes its declaration check.
	Connectors []*connector.Connector

	// ConfigPath is the config.json the daemon was started with, the one `config set` edits. Empty means the default path.
	ConfigPath string
}

// HomeRef is the seed home channel from config.json: a channel id and its kind.
// Kept platform-neutral so the caller need not import the internal state package.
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

func (options Options) operatorLanguage() i18n.Language {
	return options.languageSource()()
}

func claimInstance(ctx context.Context, layout runtimedir.Layout, instID string) (func(), error) {
	release, err := daemonlock.Instance(layout, instID)
	if err != nil {
		return nil, err
	}
	if takenErr := daemonsocket.EnsureFree(ctx, layout, daemonlink.CommandPath(layout, instID), daemonlink.EventsPath(layout, instID)); takenErr != nil {
		release()
		return nil, takenErr
	}
	return release, nil
}

func prepareTurnOutboxes(messages *clitext.Messages, log *slog.Logger, statePath string) (string, error) {
	outboxRoot, err := statedir.Outboxes(statePath)
	if err != nil {
		return "", messages.CausedFailure(i18n.English, err, clitext.ServeOutbox, nil)
	}
	if purgeErr := outbox.Purge(outboxRoot, time.Now()); purgeErr != nil {
		log.Warn("stale turn outboxes not purged", "err", purgeErr)
	}
	return outboxRoot, nil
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

func loadHubState(opts Options, log *slog.Logger) (*state.State, error) {
	obs.LogCleanup(sweepStateStaging(opts.StatePath))
	store, err := state.LoadState(opts.StatePath, state.Logger(log))
	if err != nil {
		return nil, err
	}
	sweepTranscriptStaging(filepath.Dir(opts.StatePath))
	applyHubDefaults(store, opts)
	return store, nil
}

func applyHubDefaults(store *state.State, opts Options) {
	var seed *home.Ref
	if opts.Home != nil {
		seed = &home.Ref{ID: opts.Home.ID, Type: opts.Home.Type}
	}
	store.ApplyDefaults(seed, opts.Workspace, opts.Source)
}

func hubBridgeEnv(specs []command.Spec, verbOf func(path []string) authz.Verb, contextDelta, stablePrefix bool) []string {
	bridgeEnv := startupSecretEnv()
	if pair := agentlaunch.CapabilityEnvPair(specs, verbOf); pair != "" {
		bridgeEnv = append(bridgeEnv, pair)
	}
	if contextDelta {
		bridgeEnv = append(bridgeEnv, agentlaunch.EnvContextDelta+"=1")
	}
	if stablePrefix {
		bridgeEnv = append(bridgeEnv, agentlaunch.EnvStablePrefix+"=1")
	}
	return bridgeEnv
}

func bridgeEnvOf(shared, selfTools func() []string, cut func(session string) bool) func(session string) []string {
	return func(session string) []string {
		env := shared()
		if cut(session) {
			return env
		}
		return slices.Concat(env, selfTools())
	}
}

func selfToolsBridgeEnv(selfToolsBytes int, selfToolsExposure string) []string {
	if selfToolsBytes <= 0 {
		return nil
	}
	return []string{agenttools.EnvSelfToolsBytes + "=" + strconv.Itoa(selfToolsBytes), agenttools.EnvSelfToolsExpose + "=" + selfToolsExposure}
}

func serveHubSockets(ctx context.Context, layout runtimedir.Layout, instID string, hubCore *hub) (<-chan struct{}, error) {
	eventsListener, err := daemonsocket.Listen(ctx, layout, daemonlink.EventsPath(layout, instID))
	if err != nil {
		return nil, err
	}
	commandsListener, err := daemonsocket.Listen(ctx, layout, daemonlink.CommandPath(layout, instID))
	if err != nil {
		obs.CloseRead(eventsListener)
		return nil, err
	}
	eventsReleased := hubCore.sessions.events.Serve(ctx, eventsListener)
	server := daemonsocket.Server{Commands: hubCore.operatorCommands(), JoinBudget: hubCore.teardownGrace, OnOverrun: hubCore.presence.WarnCommandOverrun}
	return allReleased(eventsReleased, server.Serve(ctx, commandsListener).Released), nil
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
	for _, set := range gws {
		if rcv, ok := set.Gateway.(gateway.SessionControlReceiver); ok {
			rcv.BindSessionControl(switchedControl{SessionControl: hubCore, kind: set.Gateway.Manifest().Kind, store: hubCore.st})
		}
	}
}

func logCompiledPlugins(log *slog.Logger) {
	plugins := plugin.Default.Plugins()
	for idx := range plugins {
		p := plugins[idx]
		log.Info("plugin compiled in", "kind", p.Manifest.Kind, "category", p.Manifest.Category, keyStatus, p.Manifest.Status)
	}
}

func startHubProbes(ctx context.Context, messages *clitext.Messages, gws []Deps, options Options, store *state.State, monitor *health.Health, instID string) {
	if options.HealthAddr != "" {
		go serveHealth(ctx, options.HealthAddr, monitor, messages, options.languageSource(), options.Warnings)
	}
	if pr := firstProber(gws); pr != nil {
		go pingLoop(ctx, pr, monitor)
	}
	if options.StatusChannel != "" {
		if cr, kind := firstReader(gws); cr != nil {
			go statusLoop(ctx, cr, options.StatusChannel, store, monitor, instID, func() bool { return store.GatewayEnabled(kind) })
		}
	}
}

// PluginHostStdinStopFlag names the plugin-host flag that ends it when its standard input closes.
const PluginHostStdinStopFlag = "stop-with-stdin"

func pluginHostCommand(ctx context.Context, self string) (*exec.Cmd, error) {
	cmd := exec.CommandContext(ctx, self, "plugin-host", "--instance", "memory-0", "--"+PluginHostStdinStopFlag)
	if _, err := cmd.StdinPipe(); err != nil {
		return nil, err
	}
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	cmd.Env = append(gitenv.Environ(), startupsecret.AnnounceKey.EnvPairs()...)
	return cmd, nil
}

func runPluginHostOnce(ctx context.Context, self string) error {
	cmd, err := pluginHostCommand(ctx, self)
	if err != nil {
		return err
	}
	return cmd.Run()
}

func (options Options) startsPluginHost() bool {
	return options.RemoteMemory != nil && options.MemoryInstance == ""
}

func startRemoteMemoryHost(ctx context.Context, self string, options Options, log *slog.Logger) {
	if !options.startsPluginHost() {
		return
	}
	hostLog := log.With("component", "plugin-host")
	go func() {
		backoff := obs.RestartBackoff()
		for ctx.Err() == nil {
			start := time.Now()
			obs.LogCleanup(runPluginHostOnce(ctx, self))
			if ctx.Err() != nil {
				return
			}
			delay := backoff.Next(time.Since(start))
			hostLog.Warn("plugin-host exited, restarting", "delay", delay)
			select {
			case <-ctx.Done():
				return
			case <-time.After(delay):
			}
		}
	}()
}

func firstProber(gws []Deps) gateway.Prober {
	for _, dep := range gws {
		if dep.Prober != nil {
			return dep.Prober
		}
	}
	return nil
}

func firstAdmin(gws []Deps) gateway.ChannelAdmin {
	for _, dep := range gws {
		if dep.Admin != nil {
			return dep.Admin
		}
	}
	return nil
}

func adminForHome(gws []Deps, current home.Ref, terminal gateway.ChannelAdmin) gateway.ChannelAdmin {
	if !home.KindOf(current.Type).HasChatGateway() {
		return terminal
	}
	if gatewaySet, ok := home.ServedBy(gws, current); ok {
		return gatewaySet.Admin
	}
	return firstAdmin(gws)
}

func firstReader(gws []Deps) (gateway.ChannelReader, string) {
	for _, dep := range gws {
		if dep.Reader != nil && dep.Gateway != nil {
			return dep.Reader, dep.Gateway.Manifest().Kind
		}
	}
	return nil, ""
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

func sweepStateStaging(path string) error {
	if path == "" {
		return nil
	}
	return atomicfile.WithRoot(filepath.Dir(path), func(root *os.Root) error {
		return atomicfile.SweepIn(root, filepath.Base(path))
	})
}

func (options Options) withModels(messages *clitext.Messages) Options {
	statePath := cmp.Or(options.StatePath, statedir.DefaultStatePath())
	if options.Prices == nil {
		options.Prices = agentlaunch.PriceSourceFor(statePath)
	}
	if options.Models == nil {
		options.Models = agentlaunch.ModelDiscoveryFor(messages, statePath, options.Prices)
	}
	return options
}
