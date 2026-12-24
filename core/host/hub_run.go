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
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connlog"
	"github.com/Herrscherd/herrscher/core/internal/health"
	"github.com/Herrscherd/herrscher/core/internal/issuetrigger"
	"github.com/Herrscherd/herrscher/core/internal/issuewebhook"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/tailscale"
	"github.com/Herrscherd/herrscher/core/keyproxy"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/otelexport"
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
func RunHub(ctx context.Context, cliMessages *clitext.Messages, hostMessages *clitext.Messages, gws []Deps, closers []contracts.Gateway, options Options) error {
	messages := hostMessages
	clock, tick, settingsErr := schedulerSettings(messages)
	if settingsErr != nil {
		closeGateways(ctx, closers, operatorLogger(options.Warnings))
		return localizeHostError(messages, cliMessages, options.operatorLanguage(), settingsErr)
	}
	serveErr := serveHub(ctx, messages, cliMessages, gws, closers, options, clock, tick)
	return localizeServeError(messages, cliMessages, options.operatorLanguage(), serveErr)
}

func localizeServeError(messages *clitext.Messages, cliMessages *clitext.Messages, lang i18n.Language, serveErr error) error {
	if text, ok := storedInstanceText(cliMessages, lang, serveErr); ok {
		return localizedHostError{text: text, cause: serveErr}
	}
	if settings, ok := errors.AsType[compactorSettingsError](serveErr); ok {
		return localizeCompactorSettings(messages, cliMessages, lang, settings)
	}
	return localizeHostError(messages, cliMessages, lang, serveErr)
}

func localizeCompactorSettings(messages *clitext.Messages, cliMessages *clitext.Messages, lang i18n.Language, settings compactorSettingsError) error {
	notice := cli.Localize(cliMessages, settings, lang).Error()
	text := messages.CausedText(lang, localized.CauseError(notice), clitext.CompactionStackNamed, map[string]any{clitext.ParamName: settings.stage})
	return localizedHostError{text: text, cause: settings}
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
	return obs.NewLogger(warningWriter(warnings), obs.ParseLevel(false, os.Getenv(obs.EnvLevel)))
}

func renderedSpecs(reg *cli.Registry, lang i18n.Language, log *slog.Logger) []contracts.Spec {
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
	compaction   compactionPolicy
	issueTargets []issuetrigger.Target
	routes       deviceRoutes
	pluginWrites pluginWritesSetting
	ignored      []config.IgnoredValue
}

func serveSettingsBeforeState(ctx context.Context, messages *clitext.Messages, options Options, tailnet tailscale.Client) (issuewebhook.Config, hubSettings, error) {
	webhook, err := hubPreflight(messages, options)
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
	settings := hubSettings{cfg: cfg, pluginWrites: resolvePluginWrites(envx.Getenv, cfg)}
	if settings.pluginWrites.unknown != "" {
		warnLive(messages, options.Warnings, options.languageSource(), clitext.WarnPluginWritesUnknown, map[string]any{clitext.ParamName: settings.pluginWrites.from, clitext.ParamValue: strconv.Quote(settings.pluginWrites.unknown)})
	}
	var envIgnored []config.IgnoredValue
	settings.contextDelta, settings.stablePrefix, envIgnored = daemonSwitches(envx.Getenv, cfg)
	warnIgnored(messages, options.Warnings, options.languageSource(), clitext.WarnEnvIgnored, envIgnored)
	settings.ignored = append(slices.Clone(cfg.Ignored), envIgnored...)
	settings.compaction, err = newCompactionPolicy(ctx, messages, options.languageSource(), options.Warnings, options.CompactPercent, options.CompactStack, options.ContextLimits)
	if err != nil {
		return hubSettings{}, messages.CausedFailure(i18n.English, err, clitext.ServeCompaction, nil)
	}
	if keysErr := checkHubKeys(ctx, messages, cfg); keysErr != nil {
		return hubSettings{}, keysErr
	}
	if settings.issueTargets, err = checkedIssueTriggerTargets(messages, cfg.IssueTriggers); err != nil {
		return hubSettings{}, err
	}
	if settings.routes, err = resolveDeviceRoutes(ctx, messages, cfg, tailnet, tailnetStartupTimeout); err != nil {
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

func serveHub(ctx context.Context, messages *clitext.Messages, cliMessages *clitext.Messages, gws []Deps, closers []contracts.Gateway, options Options, clock func() time.Time, tick time.Duration) error {
	base := operatorLogger(options.Warnings)
	defer closeGateways(ctx, closers, base)
	tailnet := tailscale.Client{Socket: tailscale.DefaultSocket}
	webhook, settings, err := serveSettingsBeforeState(ctx, messages, options, tailnet)
	if err != nil {
		return err
	}
	ctx, stopHub := context.WithCancelCause(ctx)
	intake := &issueIntake{}
	defer intake.wait()
	defer stopHub(nil)
	log := base.With("component", "serve")
	monitor := health.NewHealth(time.Now())

	options = options.withDefaultGateways(gws)
	options.sshVersion = runner.NewSSHVersion()
	announcer := stateAnnouncer{cliMessages: cliMessages, lang: options.operatorLanguage(), log: log, out: options.Warnings}
	cfg, contextDelta, stablePrefix := settings.cfg, settings.contextDelta, settings.stablePrefix
	store, err := loadHubState(options, log)
	if err != nil {
		return messages.CausedFailure(i18n.English, err, clitext.ServeLoadState, nil)
	}
	instID, releaseInstance, err := serveInstanceID(ctx, messages, announcer, store, options)
	if err != nil {
		return err
	}
	defer releaseInstance()
	loadedKeys, err := loadHubKeys(ctx, messages, cfg)
	if err != nil {
		return err
	}
	devicesListeners, err := listenOnDeviceRoutes(ctx, messages, cfg, store, settings.routes, tailnet)
	if err != nil {
		return err
	}
	defer closeDeviceListeners(devicesListeners)
	options.announced = announceDeviceRoutes(devicesListeners)
	dnssd := newAnnouncer(store, cfg, devicesListeners, startMulticastAnnouncement)
	options.announcer = dnssd

	self, execErr := os.Executable()
	obs.LogCleanup(execErr)
	startRemotePluginHosts(ctx, self, options.RemoteCategories, base)
	partDir := filepath.Dir(options.StatePath)
	sup := newHubSupervisor(ctx, self, options.Runtime, options.sshVersion, base, monitor, partDir, options.StatePath)

	reg := newRegistry(cliMessages)
	approvals := newApprovalTable(options.Warnings, reg).withRules(store).withLedger(store).withNotifications(store).withMessages(messages, options.languageSource())
	sessions, err := sessionTableAfterRestart(messages, cliMessages, options.languageSource(), store)
	if err != nil {
		return err
	}
	options.health = &healthSource{}
	options.Models = options.modelDiscovery(messages)
	options.usage = newUsageSource(messages, partDir, log)
	options.usage.prices, options.usage.models = options.Models.prices, options.Models
	options.usage.projectSessions = store.SnapshotSessions
	options.usage.defaultVendor = defaultModelVendor(options.DefaultCmd, options.Models)
	options.usage.linkedPerson = store.LinkedPersonName
	stopUsageWatch := options.usage.startWatch(ctx)
	defer stopUsageWatch()
	stopFleet := startFleetWatches(
		ctx,
		newHostWatch(store, hostReachability(messages, options.languageSource(), options.Warnings, options.Runtime, options.sshVersion), sessions.notices),
		newQuotaWatch(options.usage.readLimits, sessions.notices),
		newSkillWatch(messages, sessions.notices),
	)
	defer stopFleet()
	policy := settings.compaction
	sessions.compaction = policy
	telemetry, stopTelemetry := startTelemetryForConfig(ctx, messages, options.operatorLanguage(), log, cfg)
	defer stopTelemetry()
	sessions.telemetry = telemetry
	sessions.store = store
	sessions.relief.oldest = options.usage.oldestDaySpend
	go sessions.runDayRelief(ctx)
	sessions.quiet = noticeGate{store: store, now: time.Now}
	sessions.ledger = newOperatorPostLedger(partDir).withQuiet(sessions.quiet)
	sessions.recalls = newMemoryRecalls(memoryRecallsPath(options.StatePath), log)
	go sessions.recalls.run(ctx)
	defer sessions.recalls.flushLogged(context.WithoutCancel(ctx))
	if outboxErr := prepareTurnOutboxes(log, sessions, options.StatePath); outboxErr != nil {
		return outboxErr
	}
	options.workspaces = selfToolsWorkspaces(envx.Getenv, cfg)
	terminal := newTerminalChannelAdmin()
	options.pluginWrites = settings.pluginWrites.policy
	deps, err := buildRegistry(ctx, Deps{Admin: adminForHome(gws, store.Home, terminal)}, options, store, sup, instID, options.ContributedFamilies, reg, approvals, sessions)
	if err != nil {
		return messages.CausedFailure(i18n.English, err, clitext.ServeRegistry, nil)
	}
	sessions.keeper = deps.handler.MCPKeeper()
	specs := renderedSpecs(reg, options.Language, log)
	drift := bindSelfToolsDrift(store)
	selfTools := measuredSelfTools(reg, cfg, envx.Getenv, drift)
	measured := selfTools()
	verbOf := func(path []string) authz.Verb { return verbFacts(reg.Index(), options.pluginWrites, path) }
	sup.SetBridgeEnv(hubBridgeEnv(specs, verbOf, measured.TurnBytes(), measured.Exposure, contextDelta, stablePrefix))
	sup.SetRemoteBridgeEnv(remoteBridgeEnvNames())
	sup.SetLocalPrepare(selfToolsPreparer(selfToolsProvisioner(envx.Getenv, cfg, deps.handler.RefreshMCP), log, drift, func(session, path string) {
		warnLive(messages, options.Warnings, options.languageSource(), clitext.WarnSelfToolsHandEdited, map[string]any{clitext.ParamName: session, clitext.ParamVaultPath: path})
	}))
	wireGatewayHandler(deps.handler, gws, terminal)
	sessions.outboundMaxBytes = cfg.EffectiveOutboundMaxBytes()
	sessions.fileSenders = fileSendersOf(closers)
	sessions.gateways = gws
	sessions.salons = deps.handler
	notices := newGatewayNotices(gws, sessions.notices).withQuiet(sessions.quiet)
	defer notices.Wait()
	deps.handler.SetNoticeRouter(notices)
	deps.handler.SetProjectChanges(projectChanges{notices: sessions.notices, tell: func(session string, notice contracts.Notice) { sessions.tellGateways(ctx, session, notice) }, relay: func(session string, event contracts.Event) { sessions.relayToGateways(ctx, session, event) }})
	if fallback := accountFallbackFor(cfg, options.usage, gws, tokenDefaultOf(store)); fallback != nil {
		deps.handler.SetAccountFallback(fallback)
	}
	keys, err := serveKeyProxy(ctx, messages, log, loadedKeys, partDir, sessions)
	if err != nil {
		return err
	}
	defer CloseKeyProxy(ctx, log, keys)
	deps.handler.SetVendorOutage(keyOutage{keys: keys})
	forges, err := deps.connectors.forgeConnections(ctx)
	if err != nil {
		log.Warn("forge connections unavailable", "err", err)
	}
	inputs := newHealthInputs(messages, options.Runtime, instID, keys, gws, policy, partDir, forges, log)
	inputs.selfTools = selfTools
	inputs.models = options.Models
	inputs.configIgnored = ignoredConfigFacts(settings.ignored)
	inputs.connectors = deps.connectors
	inputs.rtk = reusedFor(rtkReuse, time.Now, measuredRTK)
	inputs.ledger = options.usage.ledger
	inputs.selfToolsAnswer = askSelfToolsServer
	inputs.interfaces = deps.uiRejected
	options.health.bind(inputs)
	runningHub := newHub(store, sup, gws, partDir, reg, monitor.Metrics(), approvals, sessions, options.pluginWrites, withWarnings(options.Warnings), withForges(deps.connectors), withLifetime(ctx), withTranscripts(deps.handler.Transcripts()))
	runningHub.deviceSpans = telemetry
	runningHub.lang = options.Language
	runningHub.language = options.languageSource()
	runningHub.hosts = newHostPlacer(messages, sessions.cliMessages, options.languageSource(), options.Warnings, store, options.Runtime, options.sshVersion, instID, nil, func() string { return sourceVersionOf(ctx, store) }, options.workspaces)
	runningHub.models = options.Models
	runningHub.seedBackend = boundSeedBackend(messages, store, connectionCatalog{configPath: options.ConfigPath, partDir: partDir, families: deps.connectors.familyNames()}, keys, runningHub.models, options.usage.limits, sessions, deps.handler.MCPKeeper())
	runningHub.desk = newApprovalDesk(messages, options.languageSource(), options.Warnings, store, deps.agents, approvals, sessions)
	runningHub.selfRestarts = newSelfRestarts(store)
	deps.notices.bind(func(session string, notice contracts.Notice) {
		runningHub.announce(session, notice)
	})
	sessions.onRegister = deps.notices.deliverHeld
	runningHub.connectors = deps.connectors
	resolveGateways := options.gatewayResolver(gws)
	withdrawCtx, cancelWithdraw := context.WithTimeout(ctx, operatorWithdrawWait)
	deps.connectors.withdrawLeft(withdrawCtx, resolveGateways, unreadableLedgerNotice(deps.notices, func() []string { return sessionNames(store) }), undrawnLedgerNotice(deps.notices, func() []string { return sessionNames(store) }))
	cancelWithdraw()
	deps.notices.bindOperator(runningHub.operatorChannel())
	syncStopped := make(chan struct{})
	go func() {
		defer close(syncStopped)
		var running sync.WaitGroup
		running.Go(func() { deps.connectors.runSyncs(ctx, log) })
		running.Go(func() {
			deps.connectors.runNotifies(ctx, log, deps.notices, func() []string { return sessionNames(store) }, resolveGateways)
		})
		running.Wait()
	}()
	runningHub.instanceID = instID
	runningHub.runtime = options.Runtime
	runningHub.gate = dayCapGate{inner: deps.handler.BudgetGate(), state: store, spend: options.usage.daySpend, log: log}
	runningHub.voices = deps.voices
	coord := wireCoordination(runningHub, deps, store, sessions)

	deps.handler.SetCoordinationReader(coordViewAdapter{c: coord})
	deps.handler.SetTurnReader(sessions)

	if startErr := intake.start(ctx, stopHub, webhook, messages, options, settings.issueTargets, store, runningHub, sessions, clock, tick, log, deps.connectors); startErr != nil {
		return startErr
	}
	sockets, err := serveHubSockets(ctx, options.Runtime, instID, runningHub)
	if err != nil {
		return err
	}
	devicesReleased := serveDeviceListeners(ctx, devicesListeners, runningHub)
	announceStopped := dnssd.run(ctx)
	liveStopped := make(chan struct{})
	go func() {
		defer close(liveStopped)
		<-ctx.Done()
		runningHub.stopLive()
	}()
	deps.schedSlot.sched = intake.sched
	intake.startScheduler(ctx)
	prWatcher := newSessionPRWatcher(sessions.cliMessages, options.languageSource(), store, forgeRepositoryGate(options.StatePath, store), openForgeSession, sessions.notices, sessions.reviewLoopFor(), sessions.Seed, func(session string, notice contracts.Notice) bool { return sessions.Notify(ctx, session, notice) }, sessions.prSightings)
	prWatchStopped := make(chan struct{})
	go func() {
		defer close(prWatchStopped)
		prWatcher.Run(ctx)
	}()
	runningHub.startReconcile(ctx)
	resumesStopped := make(chan struct{})
	go func() {
		defer close(resumesStopped)
		resumeAfterSelfRestart(ctx, store, sessions.attemptSeeder(), func(session string) string {
			return messages.For(runningHub.sessionLanguageSource(session)()).Text(clitext.DaemonRestartResumed, nil)
		}, sessions.postponeResume, log)
	}()
	monitor.SetSessions(len(store.SnapshotSessions()))
	bindSessionControl(gws, runningHub)

	log.Info("instance resolved", "instance", instID)
	logCompiledPlugins(log)
	startHubProbes(ctx, messages, gws, options, store, monitor, instID)

	log.Info("hub up; supervising sessions", "gateways", strings.Join(kindsOf(gws), ","))
	stopErr := awaitHubStop(ctx, runningHub, sup, liveStopped, allReleased(sockets, devicesReleased), log)
	movesStopped := deps.moves.stopped()
	for _, unfinished := range awaitStopsWithin(runningHub.teardownGrace, namedStop{name: "session PR watcher", done: prWatchStopped}, namedStop{name: "resume after self-restart", done: resumesStopped}, namedStop{name: "session moves", done: movesStopped}) {
		log.Warn("hub task still running at shutdown, shutdown goes on", "task", unfinished)
	}
	for _, err := range awaitSyncStop(syncStopped, syncStopWait, deps.connectors) {
		log.Error("connector sync still running at shutdown, shutdown goes on", "err", err)
	}
	<-announceStopped
	return errors.Join(stopErr, webhookFailure(ctx))
}

func unreadableLedgerNotice(notices *noticeSlot, sessions func() []string) func(family string) {
	return func(family string) {
		notices.hold(contracts.Notice{Code: contracts.CodeOperatorLedgerUnreadable, Args: []contracts.Arg{contracts.Text(noticeParamFamily, family)}})
		notices.deliverHeldTo(sessions())
	}
}

func undrawnLedgerNotice(notices *noticeSlot, sessions func() []string) func(family string) {
	return func(family string) {
		notices.hold(contracts.Notice{Code: contracts.CodeOperatorPostUndrawn, Args: []contracts.Arg{contracts.Text(noticeParamFamily, family)}})
		notices.deliverHeldTo(sessions())
	}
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
	ctx, cancel := context.WithTimeout(context.Background(), budget)
	defer cancel()
	var unfinished []string
	for _, stop := range stops {
		select {
		case <-stop.done:
		case <-ctx.Done():
			if !isClosed(stop.done) {
				unfinished = append(unfinished, stop.name)
			}
		}
	}
	return unfinished
}

func openConnectionJournal(messages *clitext.Messages, partDir string) (*connlog.Store, error) {
	journal, err := connlog.Open(filepath.Join(partDir, connectionLogDir))
	if err != nil {
		return nil, messages.CausedFailure(i18n.English, err, clitext.ServeConnectionLog, nil)
	}
	return journal, nil
}

func serveKeyProxy(ctx context.Context, messages *clitext.Messages, log *slog.Logger, loadedKeys keyproxy.Loaded, partDir string, sessions *sessionTable) (*keyproxy.Proxy, error) {
	var disabled *keyproxy.Proxy
	if !loadedKeys.Enabled() {
		return disabled, nil
	}
	journal, err := openConnectionJournal(messages, partDir)
	if err != nil {
		return nil, err
	}
	keys, err := loadedKeys.Serve(ctx, log, callJournal{store: journal, log: log})
	if err != nil {
		return nil, messages.CausedFailure(i18n.English, err, clitext.ServeKeyProxy, nil)
	}
	sessions.relay.attach(keys, journal)
	return keys, nil
}
