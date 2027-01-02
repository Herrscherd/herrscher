package host

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/agentlaunch"
	"github.com/Herrscherd/herrscher/core/agenttools"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/errortext"
	"github.com/Herrscherd/herrscher/core/internal/access/pluginwrites"
	"github.com/Herrscherd/herrscher/core/internal/agent/provision"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/commandregistry"
	"github.com/Herrscherd/herrscher/core/internal/connection/hosted"
	"github.com/Herrscherd/herrscher/core/internal/connection/relay"
	"github.com/Herrscherd/herrscher/core/internal/connlog"
	"github.com/Herrscherd/herrscher/core/internal/devicelink"
	"github.com/Herrscherd/herrscher/core/internal/health"
	"github.com/Herrscherd/herrscher/core/internal/healthcheck"
	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/internal/issuetrigger"
	"github.com/Herrscherd/herrscher/core/internal/issuewebhook"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/session/compaction"
	"github.com/Herrscherd/herrscher/core/internal/session/coordination"
	"github.com/Herrscherd/herrscher/core/internal/session/outfiles"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/hostview"
	"github.com/Herrscherd/herrscher/core/internal/state/skillview"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/internal/tailscale"
	"github.com/Herrscherd/herrscher/core/internal/usagefeed"
	"github.com/Herrscherd/herrscher/core/internal/warnsink"
	"github.com/Herrscherd/herrscher/core/keyproxy"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/otelexport"
	"github.com/Herrscherd/herrscher/core/statedir"
	"github.com/Herrscherd/herrscher/core/usage"
	"github.com/Herrscherd/herrscher/core/vault"
)

func startTelemetry(ctx context.Context, messages *clitext.Messages, lang i18n.Language, log *slog.Logger, off bool) (otelexport.Exporter, func()) {
	if off {
		log.Info("turn telemetry disabled", "reason", messages.For(lang).Text(clitext.TelemetryDisabledByConfig, nil))
		return otelexport.Exporter{}, func() {}
	}
	telemetry, err := otelexport.Setup(ctx, os.LookupEnv)
	if err != nil {
		log.Warn("turn telemetry disabled", "reason", telemetryDisabledText(messages, lang, err), "err", err)
	}
	return telemetry, func() {
		if shutdownErr := telemetry.Shutdown(ctx); shutdownErr != nil {
			log.Warn("turn telemetry did not flush before exit", "err", shutdownErr)
		}
	}
}

func startTelemetryForConfig(ctx context.Context, messages *clitext.Messages, lang i18n.Language, log *slog.Logger, cfg config.Config) (otelexport.Exporter, func()) {
	return startTelemetry(ctx, messages, lang, log, cfg.TelemetryOff())
}

func telemetryDisabledText(messages *clitext.Messages, lang i18n.Language, err error) string {
	switch {
	case errors.Is(err, otelexport.ErrInvalidEndpoint):
		return messages.For(lang).Text(clitext.TelemetryEndpointInvalid, nil)
	case errors.Is(err, otelexport.ErrUnsupportedProtocol):
		return messages.For(lang).Text(clitext.TelemetryProtocolUnsupported, nil)
	}
	return messages.For(lang).Text(clitext.TelemetryExporterFailed, nil)
}

// RunHub is the always-on multi-gateway daemon: it supervises one pure-runner
// bridge per persisted session, drives each session's turns over a control
// Acceptor (fanning events out to every bound gateway), and serves
// health/liveness. gws are the gateway sets the daemon owns (built from the
// registry by the caller). Command dispatch no longer runs here.
// Session/service commands run through the operator CLI (see NewRegistry).
func RunHub(ctx context.Context, messages *clitext.Messages, gws []Deps, closers []gateway.Gateway, options Options) error {
	clock, tick, settingsErr := schedulerSettings(messages)
	if settingsErr != nil {
		closeGateways(ctx, closers, operatorLogger(options.Warnings))
		return errortext.Localize(messages, options.operatorLanguage(), settingsErr)
	}
	serveErr := serveHub(ctx, messages, gws, closers, options, clock, tick)
	return localizeServeError(messages, options.operatorLanguage(), serveErr)
}

func localizeServeError(messages *clitext.Messages, lang i18n.Language, serveErr error) error {
	if settings, ok := errors.AsType[*compaction.SettingsError](serveErr); ok {
		return localizeCompactorSettings(messages, lang, settings)
	}
	return errortext.Localize(messages, lang, serveErr)
}

func localizeCompactorSettings(messages *clitext.Messages, lang i18n.Language, settings *compaction.SettingsError) error {
	notice := cli.Localize(messages, settings, lang).Error()
	text := messages.CausedText(lang, localized.CauseError(notice), clitext.CompactionStackNamed, map[string]any{clitext.ParamName: settings.Stage})
	return cli.Phrase(text, settings)
}

func (options Options) gatewayResolver(gws []Deps) func() []Deps {
	if options.LiveGateways != nil {
		return options.LiveGateways
	}
	return func() []Deps { return gws }
}

func (options Options) withDefaultGateways(gws []Deps) Options {
	if options.DefaultGateways == nil {
		options.DefaultGateways = kindsOf(gws)
	}
	return options
}

func operatorLogger(warnings io.Writer) *slog.Logger {
	return obs.NewLogger(warnsink.Writer(warnings), obs.ParseLevel(false, os.Getenv(obs.EnvLevel)))
}

func renderedSpecs(reg *cli.Registry, lang i18n.Language, log *slog.Logger) []command.Spec {
	specs, err := reg.Specs(lang)
	if err != nil {
		log.Warn("command help texts not fully rendered", "err", err)
	}
	return specs
}

type hubSettings struct {
	cfg          config.Config
	contextDelta bool
	stablePrefix bool
	compaction   *compaction.Policy
	issueTargets []issuetrigger.Target
	devicePlan   devicelink.Plan
	pluginWrites pluginwrites.Setting
	ignored      []config.IgnoredValue
}

func serveSettingsBeforeState(ctx context.Context, messages *clitext.Messages, options Options, tailnet tailscale.Client) (issuewebhook.Config, hubSettings, error) {
	if options.Runtime.Dir() == "" {
		return issuewebhook.Config{}, hubSettings{}, errNoRuntimeLayout
	}
	webhook, err := issueWebhookSettings(messages)
	if err != nil {
		return issuewebhook.Config{}, hubSettings{}, err
	}
	settings, err := hubSettingsBeforeState(ctx, messages, options, tailnet)
	if err != nil {
		return issuewebhook.Config{}, hubSettings{}, err
	}
	return webhook, settings, nil
}

func hubSettingsBeforeState(ctx context.Context, messages *clitext.Messages, options Options, tailnet tailscale.Client) (hubSettings, error) {
	cfg, err := loadHubConfig(messages, options.ConfigPath)
	if err != nil {
		return hubSettings{}, err
	}
	warnIgnored(messages, options.Warnings, options.languageSource(), clitext.WarnConfigIgnored, cfg.Ignored)
	settings := hubSettings{cfg: cfg, pluginWrites: pluginwrites.Resolve(envx.Getenv, cfg)}
	if settings.pluginWrites.Unknown != "" {
		warnLive(messages, options.Warnings, options.languageSource(), clitext.WarnPluginWritesUnknown, map[string]any{clitext.ParamName: settings.pluginWrites.From, clitext.ParamValue: strconv.Quote(settings.pluginWrites.Unknown)})
	}
	var envIgnored []config.IgnoredValue
	settings.contextDelta, settings.stablePrefix, envIgnored = agentlaunch.DaemonSwitches(envx.Getenv, cfg)
	warnIgnored(messages, options.Warnings, options.languageSource(), clitext.WarnEnvIgnored, envIgnored)
	settings.ignored = append(slices.Clone(cfg.Ignored), envIgnored...)
	settings.compaction, err = options.compactionPolicy(ctx, messages)
	if err != nil {
		return hubSettings{}, messages.CausedFailure(i18n.English, err, clitext.ServeCompaction, nil)
	}
	if keysErr := checkHubKeys(ctx, messages, cfg); keysErr != nil {
		return hubSettings{}, keysErr
	}
	if settings.issueTargets, err = checkedIssueTriggerTargets(messages, cfg.IssueTriggers); err != nil {
		return hubSettings{}, err
	}
	if settings.devicePlan, err = devicelink.Resolve(ctx, messages, deviceSettings(cfg), tailnet); err != nil {
		return hubSettings{}, err
	}
	return settings, nil
}

func checkHubKeys(ctx context.Context, messages *clitext.Messages, cfg config.Config) error {
	if err := keyproxy.Check(ctx, cfg.Keys, keyproxy.OSLoader()); err != nil && !errors.Is(err, keyproxy.ErrDisabled) {
		return messages.CausedFailure(i18n.English, err, clitext.ServeKeyProxy, nil)
	}
	return nil
}

func loadHubKeys(ctx context.Context, messages *clitext.Messages, cfg config.Config) (keyproxy.Loaded, error) {
	loaded, err := keyproxy.Load(ctx, cfg.Keys, keyproxy.OSLoader())
	if err != nil && !errors.Is(err, keyproxy.ErrDisabled) {
		return keyproxy.Loaded{}, messages.CausedFailure(i18n.English, err, clitext.ServeKeyProxy, nil)
	}
	return loaded, nil
}

func serveHub(ctx context.Context, messages *clitext.Messages, gws []Deps, closers []gateway.Gateway, options Options, clock func() time.Time, tick time.Duration) error {
	base := operatorLogger(options.Warnings)
	defer closeGateways(ctx, closers, base)
	tailnet := tailscale.Client{Socket: tailscale.DefaultSocket}
	webhook, settings, err := serveSettingsBeforeState(ctx, messages, options, tailnet)
	if err != nil {
		return err
	}
	defer options.releaseRemoteMemory()
	ctx, stopHub := context.WithCancelCause(ctx)
	defer stopHub(nil)
	log := base.With("component", "serve")
	monitor := health.NewHealth(time.Now())

	options = options.withDefaultGateways(gws)
	options.sshVersion = runner.NewSSHVersion()
	cfg, contextDelta, stablePrefix := settings.cfg, settings.contextDelta, settings.stablePrefix
	store, err := loadHubState(options, log)
	if err != nil {
		return messages.CausedFailure(i18n.English, err, clitext.ServeLoadState, nil)
	}
	instID, releaseInstance, err := serveInstanceID(ctx, messages, log, options, store)
	if err != nil {
		return err
	}
	defer releaseInstance()
	loadedKeys, err := loadHubKeys(ctx, messages, cfg)
	if err != nil {
		return err
	}
	deviceAccess := devicelink.NewAccess(messages, settings.devicePlan, store, store, time.Now)
	if startErr := deviceAccess.Start(ctx); startErr != nil {
		return startErr
	}
	defer deviceAccess.Close()
	options.deviceAccess = deviceAccess
	options.announcer = deviceAccess.Announcer()

	self, execErr := os.Executable()
	obs.LogCleanup(execErr)
	startRemoteMemoryHost(ctx, self, options, base)
	partDir := filepath.Dir(options.StatePath)

	reg := commandregistry.New(messages)
	telemetry, stopTelemetry := startTelemetryForConfig(ctx, messages, options.operatorLanguage(), log, cfg)
	defer stopTelemetry()
	recalls := openMemoryRecalls(options.StatePath, log)
	go recalls.Run(ctx)
	defer recalls.FlushLogged(context.WithoutCancel(ctx))
	outboxRoot, err := prepareTurnOutboxes(messages, log, options.StatePath)
	if err != nil {
		return err
	}
	keys, leases, err := serveKeyProxy(ctx, messages, log, loadedKeys, partDir)
	if err != nil {
		return err
	}
	defer CloseKeyProxy(ctx, log, keys)
	sessions, err := sessionTableAfterRestart(tableNeeds{
		messages:         messages,
		language:         options.languageSource(),
		store:            store,
		keeper:           mcpregistry.NewKeeper(vault.DefaultDir()),
		memories:         options.memorySource(messages),
		recalls:          recalls,
		compaction:       settings.compaction,
		telemetry:        telemetry,
		gateways:         gws,
		quiet:            quietGateOf(store, time.Now, runAfter),
		noticeRoutes:     store.NoticePolicy,
		ledger:           operatorLedgerIn(partDir),
		relay:            leases,
		outboxRoot:       outboxRoot,
		outboundMaxBytes: cfg.EffectiveOutboundMaxBytes(),
		fileSenders:      outfiles.SendersOf(closers),
	})
	if err != nil {
		return err
	}
	approvals := newApprovals(messages, options.languageSource(), options.Warnings, store, sessions, reg.Index())
	options = options.withModels(messages)
	options.ledger = usagefeed.LedgerIn(partDir, log)
	limits := usagefeed.NewLimitsCache()
	options.usage = usagefeed.NewReporter(usagefeed.Needs{
		Messages:      messages,
		Store:         store,
		PartDir:       partDir,
		Ledger:        options.ledger,
		Limits:        limits,
		Models:        options.Models,
		Prices:        options.Prices,
		DefaultVendor: agentlaunch.DefaultVendor(options.DefaultCmd, options.Models),
		Log:           log,
	})
	stopUsageWatch := usagefeed.Watch(ctx, options.usage)
	defer stopUsageWatch()
	dialer := hostDialer(messages, options.languageSource(), options.Warnings, options.Runtime, options.sshVersion)
	stopFleet := startFleetWatches(
		ctx,
		newHostWatch(store, dialer, sessions.notices),
		usage.NewQuotaWatch(options.usage.Limits, sessions.notices.Fleet),
		newSkillWatch(sessions.memories, sessions.notices),
	)
	defer stopFleet()
	go sessions.relief.Run(ctx, options.usage.OldestDaySpend)
	options.workspaces = agenttools.Workspaces(envx.Getenv, cfg)
	options.gatewayKinds = kindsOf(gws)
	options.pluginWrites = settings.pluginWrites.Policy
	options.keys = keys
	options.fallback = usagefeed.FallbackFor(cfg, options.usage, usagefeed.TokenDefaultOf(store))
	drift := agenttools.WatchDrift(store)
	selfTools := agenttools.Measured(reg, cfg, envx.Getenv, drift)
	verbOf := func(path []string) authz.Verb { return verbFacts(reg.Index(), options.pluginWrites, path) }
	languages := spokenLanguages{fallback: options.languageSource(), store: store}
	shells := newShellWatch(store)
	bridges := supervisor.Needs{
		Bin:        self,
		Layout:     options.Runtime,
		SSHVersion: options.sshVersion,
		Log:        base,
		Metrics:    monitor.Metrics(),
		AgentsRoot: statedir.Agents(options.StatePath),
		StatePath:  options.StatePath,
		BridgeEnv: bridgeEnvOf(
			sync.OnceValue(func() []string {
				return hubBridgeEnv(renderedSpecs(reg, options.Language, log), verbOf, contextDelta, stablePrefix)
			}),
			sync.OnceValue(func() []string {
				measured := selfTools()
				return selfToolsBridgeEnv(measured.TurnBytes(), measured.Exposure)
			}),
			store.SelfToolsCut,
		),
		RemoteEnv: remoteBridgeEnvNames(),
		Failed:    newSessionFailures(store, sessions, languages, shells).report,
	}
	deps := newHostEngines(ctx, registryAssembly{
		admins:    channelAdminsOf(gws, store.Home, gatewayCutOf(store)),
		options:   options,
		store:     store,
		instID:    instID,
		registry:  reg,
		approvals: approvals,
		sessions:  sessions,
		line:      daemonLine{sessions: sessions, languages: languages},
		bridges: func(folders *provision.Desk) supervisor.Needs {
			bridges.LocalPrepare = agenttools.Preparer(agenttools.Provisioner(envx.Getenv, cfg, folders.Refresh), log, drift, func(session, path string) {
				warnLive(messages, options.Warnings, options.languageSource(), clitext.WarnSelfToolsHandEdited, map[string]any{clitext.ParamName: session, clitext.ParamVaultPath: path})
			})
			return bridges
		},
	})
	defer deps.announced.Wait()
	stopPresence := startFleetWatches(ctx, newSessionPresence(gws, store, deps.voices, log))
	defer stopPresence()
	forges, err := deps.connectors.families.ForgeConnections(ctx)
	if err != nil {
		log.Warn("forge connections unavailable", "err", err)
	}
	suite := healthcheck.New(options.healthNeeds(healthSources{
		messages:   messages,
		instanceID: instID,
		ignored:    settings.ignored,
		keys:       keys,
		gateways:   gws,
		forges:     forges,
		selfTools:  agenttools.WithAgents(selfTools, deps.agents.List),
		interfaces: rejectedInterfaces(deps.ui.Interfaces),
		connectors: deps.connectors.families,
		compaction: settings.compaction,
		turnWaits:  sessions.turnWaits,
		store:      store,
	}))
	cohorts := coordination.NewCohorts()
	runningHub := newHub(hubNeeds{
		store:        store,
		reg:          reg,
		sessions:     sessions,
		approvals:    approvals,
		infos:        deps.infos,
		cohorts:      cohorts,
		forges:       deps.connectors.families,
		warnings:     options.Warnings,
		languages:    languages,
		gateways:     gws,
		writes:       options.pluginWrites,
		connectors:   deps.connectors.commands,
		accessAsked:  deps.access.Asked,
		asked:        deps.asked,
		selfRestarts: newSelfRestarts(store),
		budget:       deps.budget,
		voices:       deps.voices,
		agents:       deps.agents,
		partDir:      partDir,
		seedBackend:  boundSeedBackend(messages, store, deps.directory, keys, options.Models, limits, sessions, deps.access, sessionMCPConfigs(store, sessions.keeper)),
		models:       options.Models,
		metrics:      monitor.Metrics(),
		deviceSpans:  telemetry,
		instanceID:   instID,
		runtime:      options.Runtime,
		shells:       shells,
		mentions:     mentionReader{facts: deps.forge, store: store},
		bridges:      deps.supervisor,
		machines:     newHostPlacer(messages, store, hostview.NewPlacement(store, dialer, func() string { return hostview.SourceVersion(ctx, store) }), instID, nil, options.workspaces),
		claim:        deps.lifecycle.Desk.Reserve,
		foresee:      deps.lifecycle.Desk.Foresee,
		stopped:      ctx.Done(),
		turnReviews:  sessionforge.NewTurnReviews(deps.forge, log),
	})
	schedules := newHostScheduler(store, runningHub, sessions.Seed, clock, tick, log)
	coordinator := newCoordinator(runningHub, cohorts, deps, store, sessions, log)
	served := runningHub.serving(coordinator, schedules, suite)
	runningHub.records.turnReviews.Bind(served.delegateReview)
	err = mountCommandTree(ctx, deps, served)
	if err != nil {
		return messages.CausedFailure(i18n.English, err, clitext.ServeRegistry, nil)
	}
	skillview.RetireOrphans(ctx, store, options.StatePath, log)
	resolveGateways := options.gatewayResolver(gws)
	withdrawCtx, cancelWithdraw := context.WithTimeout(ctx, connectors.WithdrawWait)
	deps.connectors.families.WithdrawLeft(withdrawCtx, currentGateways(resolveGateways))
	sessions.withdrawLeftPosts(withdrawCtx, resolveGateways())
	cancelWithdraw()
	syncStopped := make(chan struct{})
	go func() {
		defer close(syncStopped)
		var running sync.WaitGroup
		running.Go(func() { deps.connectors.families.RunSyncs(ctx, log) })
		running.Go(func() {
			deps.connectors.families.RunNotifies(ctx, log, currentGateways(resolveGateways))
		})
		running.Wait()
	}()

	var background sync.WaitGroup
	defer background.Wait()
	defer stopHub(nil)
	issues, err := openIssueIntake(ctx, stopHub, &background, webhook, issuetrigger.Needs{
		Store:    store,
		Open:     issueTriggerOpener(deps.connectors.families),
		Sessions: runningHub,
		Seed:     sessions.Seed,
		Messages: messages,
		Language: options.languageSource(),
		Now:      clock,
		Announce: sessions.notices.Fleet,
		Log:      log,
		Targets:  settings.issueTargets,
	})
	if err != nil {
		return err
	}
	sockets, err := serveHubSockets(ctx, options.Runtime, instID, runningHub)
	if err != nil {
		return err
	}
	devicesReleased := deviceAccess.Serve(ctx, deviceChannels{hub: runningHub})
	announceStopped := deviceAccess.Announcer().Run(ctx)
	liveStopped := make(chan struct{})
	go func() {
		defer close(liveStopped)
		<-ctx.Done()
		runningHub.presence.StopLive()
	}()
	background.Go(func() { schedules.Run(ctx) })
	background.Go(func() { issues.Run(ctx, tick) })
	background.Go(func() { skillview.Repos(store).Keep(ctx, log, skillview.ReviewRights(store)) })
	checks := newCILoop(sessions.messages, options.languageSource(), store, sessions.notices, sessions.Seed, func(session string, notice contracts.Notice) bool { return sessions.Notify(ctx, session, notice) })
	forgeWatcher := sessionforge.NewWatcher(deps.forge, checks)
	forgeWatchStopped := make(chan struct{})
	go func() {
		defer close(forgeWatchStopped)
		forgeWatcher.Run(WithLocalOperator(ctx))
	}()
	runningHub.presence.Reconcile(ctx)
	resumesStopped := make(chan struct{})
	go func() {
		defer close(resumesStopped)
		newSelfRestartResumption(runningHub, store, log).Run(ctx)
	}()
	monitor.SetSessions(len(store.SnapshotSessions()))
	bindSessionControl(gws, runningHub)

	log.Info("instance resolved", "instance", instID)
	logCompiledPlugins(log)
	startHubProbes(ctx, messages, gws, options, store, monitor, instID)

	log.Info("hub up; supervising sessions", "gateways", strings.Join(kindsOf(gws), ","))
	stopErr := awaitHubStop(ctx, runningHub, deps.supervisor, liveStopped, allReleased(sockets, devicesReleased), log)
	movesStopped := deps.moves.Stopped()
	for _, unfinished := range awaitStopsWithin(runningHub.teardownGrace, namedStop{name: "session PR watcher", done: forgeWatchStopped}, namedStop{name: "resume after self-restart", done: resumesStopped}, namedStop{name: "session moves", done: movesStopped}, namedStop{name: "turn-end pushes", done: runningHub.records.turnPushes.Stop()}, namedStop{name: "turn reviews", done: runningHub.records.turnReviews.Stop()}) {
		log.Warn("hub task still running at shutdown, shutdown goes on", "task", unfinished)
	}
	for _, err := range deps.connectors.families.AwaitSyncs(syncStopped, hosted.SyncStopWait) {
		log.Error("connector sync still running at shutdown, shutdown goes on", "err", err)
	}
	<-announceStopped
	return errors.Join(stopErr, webhookFailure(ctx))
}

func sessionNames(store *state.State) []string {
	snapshot := store.SnapshotSessions()
	names := make([]string, 0, len(snapshot))
	for index := range snapshot {
		names = append(names, snapshot[index].Name)
	}
	return names
}

type namedStop struct {
	name string
	done <-chan struct{}
}

func awaitStopsWithin(budget time.Duration, stops ...namedStop) []string {
	window, cancel := inflight.NewWindow(budget, budget)
	defer cancel()
	var unfinished []string
	for _, stop := range stops {
		if !window.Finished(stop.done) {
			unfinished = append(unfinished, stop.name)
		}
	}
	return unfinished
}

const connectionLogDir = "connlog"

func openConnectionJournal(messages *clitext.Messages, partDir string) (*connlog.Store, error) {
	journal, err := connlog.Open(filepath.Join(partDir, connectionLogDir))
	if err != nil {
		return nil, messages.CausedFailure(i18n.English, err, clitext.ServeConnectionLog, nil)
	}
	return journal, nil
}

func serveKeyProxy(ctx context.Context, messages *clitext.Messages, log *slog.Logger, loadedKeys keyproxy.Loaded, partDir string) (*keyproxy.Proxy, *relay.Hub, error) {
	if !loadedKeys.Enabled() {
		return nil, relay.New(nil, nil), nil
	}
	journal, err := openConnectionJournal(messages, partDir)
	if err != nil {
		return nil, nil, err
	}
	keys, err := loadedKeys.Serve(ctx, log, relay.NewRecorder(journal, log))
	if err != nil {
		return nil, nil, messages.CausedFailure(i18n.English, err, clitext.ServeKeyProxy, nil)
	}
	return keys, relay.New(keys, journal), nil
}
