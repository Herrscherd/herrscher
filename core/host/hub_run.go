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
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connlog"
	"github.com/Herrscherd/herrscher/core/internal/devicelink"
	"github.com/Herrscherd/herrscher/core/internal/health"
	"github.com/Herrscherd/herrscher/core/internal/healthcheck"
	"github.com/Herrscherd/herrscher/core/internal/inflight"
	"github.com/Herrscherd/herrscher/core/internal/issuetrigger"
	"github.com/Herrscherd/herrscher/core/internal/issuewebhook"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/session/compaction"
	"github.com/Herrscherd/herrscher/core/internal/session/outfiles"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/tailscale"
	"github.com/Herrscherd/herrscher/core/internal/warnsink"
	"github.com/Herrscherd/herrscher/core/keyproxy"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/otelexport"
	"github.com/Herrscherd/herrscher/core/usage"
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
func RunHub(ctx context.Context, messages *clitext.Messages, gws []Deps, closers []contracts.Gateway, options Options) error {
	clock, tick, settingsErr := schedulerSettings(messages)
	if settingsErr != nil {
		closeGateways(ctx, closers, operatorLogger(options.Warnings))
		return LocalizeError(messages, options.operatorLanguage(), settingsErr)
	}
	serveErr := serveHub(ctx, messages, gws, closers, options, clock, tick)
	return localizeServeError(messages, options.operatorLanguage(), serveErr)
}

func localizeServeError(messages *clitext.Messages, lang i18n.Language, serveErr error) error {
	if settings, ok := errors.AsType[*compaction.SettingsError](serveErr); ok {
		return localizeCompactorSettings(messages, lang, settings)
	}
	return LocalizeError(messages, lang, serveErr)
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
	compaction   *compaction.Policy
	issueTargets []issuetrigger.Target
	devicePlan   devicelink.Plan
	pluginWrites pluginWritesSetting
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
	settings := hubSettings{cfg: cfg, pluginWrites: resolvePluginWrites(envx.Getenv, cfg)}
	if settings.pluginWrites.unknown != "" {
		warnLive(messages, options.Warnings, options.languageSource(), clitext.WarnPluginWritesUnknown, map[string]any{clitext.ParamName: settings.pluginWrites.from, clitext.ParamValue: strconv.Quote(settings.pluginWrites.unknown)})
	}
	var envIgnored []config.IgnoredValue
	settings.contextDelta, settings.stablePrefix, envIgnored = daemonSwitches(envx.Getenv, cfg)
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

func serveHub(ctx context.Context, messages *clitext.Messages, gws []Deps, closers []contracts.Gateway, options Options, clock func() time.Time, tick time.Duration) error {
	base := operatorLogger(options.Warnings)
	defer closeGateways(ctx, closers, base)
	tailnet := tailscale.Client{Socket: tailscale.DefaultSocket}
	webhook, settings, err := serveSettingsBeforeState(ctx, messages, options, tailnet)
	if err != nil {
		return err
	}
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
	deviceDoors, err := devicelink.Open(ctx, messages, settings.devicePlan, store, time.Now)
	if err != nil {
		return err
	}
	defer deviceDoors.Close()
	options.deviceRoutes = deviceDoors.Routes()
	options.announcer = deviceDoors.Announcer()

	self, execErr := os.Executable()
	obs.LogCleanup(execErr)
	startRemotePluginHosts(ctx, self, options.RemoteCategories, base)
	partDir := filepath.Dir(options.StatePath)
	sup := newHubSupervisor(ctx, self, options.Runtime, options.sshVersion, base, monitor, partDir, options.StatePath)

	reg := newRegistry(messages)
	sessions, err := sessionTableAfterRestart(messages, options.languageSource(), store)
	if err != nil {
		return err
	}
	approvals := newApprovals(messages, options.languageSource(), options.Warnings, store, sessions, reg.Index())
	options.health = &healthSource{}
	options = options.withModels(messages)
	options.ledger = usageLedgerIn(partDir, log)
	limits := newLimitsCache()
	paying := newUsageAccounts(messages, options.Models, store.SnapshotSessions)
	options.usage = usage.NewReporter(usage.Needs{
		Ledger:        options.ledger,
		Limits:        limits,
		Transcripts:   usageTranscriptsIn(partDir, log),
		Prices:        options.Prices,
		Targets:       paying.targets,
		Homes:         paying.homes,
		ProjectCounts: paying.projectCounts,
		DefaultVendor: defaultModelVendor(options.DefaultCmd, options.Models),
		LinkedPerson:  store.LinkedPersonName,
		Log:           log,
	})
	stopUsageWatch := startUsageWatch(ctx, options.usage)
	defer stopUsageWatch()
	dialer := hostDialer(messages, options.languageSource(), options.Warnings, options.Runtime, options.sshVersion)
	stopFleet := startFleetWatches(
		ctx,
		newHostWatch(store, dialer, sessions.notices),
		newQuotaWatch(options.usage.Limits, sessions.notices),
		newSkillWatch(messages, sessions.notices),
	)
	defer stopFleet()
	sessions.compaction = settings.compaction
	telemetry, stopTelemetry := startTelemetryForConfig(ctx, messages, options.operatorLanguage(), log, cfg)
	defer stopTelemetry()
	sessions.telemetry = telemetry
	sessions.store = store
	sessions.relief.oldest = options.usage.OldestDaySpend
	go sessions.runDayRelief(ctx)
	sessions.quiet = quietGateOf(store, time.Now, runAfter)
	sessions.ledger = operatorLedgerIn(partDir)
	sessions.recalls = openMemoryRecalls(options.StatePath, log)
	go sessions.recalls.Run(ctx)
	defer sessions.recalls.FlushLogged(context.WithoutCancel(ctx))
	if outboxErr := prepareTurnOutboxes(log, sessions, options.StatePath); outboxErr != nil {
		return outboxErr
	}
	options.workspaces = selfToolsWorkspaces(envx.Getenv, cfg)
	options.gatewayKinds = kindsOf(gws)
	terminal := newTerminalChannelAdmin()
	options.pluginWrites = settings.pluginWrites.policy
	deps, err := buildRegistry(ctx, Deps{Admin: adminForHome(gws, store.Home, terminal)}, options, store, sup, instID, options.ContributedFamilies, reg, approvals, sessions)
	if err != nil {
		return messages.CausedFailure(i18n.English, err, clitext.ServeRegistry, nil)
	}
	specs := renderedSpecs(reg, options.Language, log)
	drift := bindSelfToolsDrift(store)
	retireOrphanSkillProjections(ctx, store, options.StatePath, log)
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
	sessions.fileSenders = outfiles.SendersOf(closers)
	sessions.gateways = gws
	sessions.salons = deps.handler
	notices := newGatewayNotices(gws, sessions.notices).withQuiet(sessions.quiet)
	defer notices.Wait()
	deps.handler.SetNoticeRouter(notices)
	deps.handler.SetProjectChanges(projectChanges{notices: sessions.notices, tell: func(session string, notice contracts.Notice) { sessions.tellGateways(ctx, session, notice) }, relay: func(session string, event contracts.Event) { sessions.relayToGateways(ctx, session, event) }})
	if fallback := accountFallbackFor(cfg, options.usage, tokenDefaultOf(store)); fallback != nil {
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
	options.health.bind(healthcheck.New(healthcheck.Needs{
		Now:           time.Now,
		Daemon:        servedDaemon(options.Runtime, instID),
		ConfigIgnored: ignoredConfigFacts(settings.ignored),
		Keys:          checkedKeys(keys),
		LiveGateways:  kindsOf(gws),
		Accounts:      accountsToCheck(messages),
		Models: func(vendor string, access contracts.ProbeAccess) contracts.ProbeAccess {
			return options.Models.ProbeAccess(contracts.Default.Backends(), vendor, access)
		},
		Forges:    checkedForges(forges),
		SelfTools: selfTools,
		AskSelfTools: func(ctx context.Context) (int, error) {
			return askSelfToolsServer(ctx, daemonlink.CommandPath(options.Runtime, instID))
		},
		Interfaces:  deps.uiRejected,
		RTK:         measuredRTK,
		Connectors:  deps.connectors.checked(),
		Compactors:  settings.compaction.Stack(),
		Compactions: func() healthcheck.CompactionHistory { return lastCompactions(options.ledger) },
	}))
	runningHub := newHub(store, sup, gws, partDir, reg, monitor.Metrics(), approvals, sessions, options.pluginWrites, withWarnings(options.Warnings), withForges(deps.connectors), withAccess(deps.access), withLifetime(ctx), withTranscripts(deps.handler.Transcripts()), withResumeClaims(deps.handler.ClaimResumedWorkdir))
	runningHub.deviceSpans = telemetry
	runningHub.lang = options.Language
	runningHub.language = options.languageSource()
	runningHub.hosts = newHostPlacer(messages, store, newPlacement(store, dialer, func() string { return sourceVersionOf(ctx, store) }), instID, nil, options.workspaces)
	runningHub.models = options.Models
	runningHub.seedBackend = boundSeedBackend(messages, store, deps.directory, keys, runningHub.models, limits, sessions, deps.access, sessions.keeper)
	runningHub.asked = deps.asked
	runningHub.selfRestarts = newSelfRestarts(store)
	deps.notices.bind(func(session string, notice contracts.Notice) {
		runningHub.announce(session, notice)
	})
	sessions.onRegister = deps.notices.deliverHeld
	runningHub.connectors = deps.connectors
	resolveGateways := options.gatewayResolver(gws)
	withdrawCtx, cancelWithdraw := context.WithTimeout(ctx, connectors.WithdrawWait)
	deps.connectors.withdrawLeft(withdrawCtx, resolveGateways, unreadableLedgerNotice(deps.notices, func() []string { return sessionNames(store) }), undrawnLedgerNotice(deps.notices, func() []string { return sessionNames(store) }))
	sessions.withdrawLeftPosts(withdrawCtx, resolveGateways())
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
	runningHub.gate = dayCapGate{inner: deps.handler.BudgetGate(), state: store, spend: options.usage.DaySpend, log: log}
	runningHub.voices = deps.voices
	coord := wireCoordination(runningHub, deps, store, sessions)

	deps.handler.SetCoordinationReader(coordViewAdapter{c: coord})
	deps.handler.SetTurnReader(sessions)

	var background sync.WaitGroup
	defer background.Wait()
	defer stopHub(nil)
	issues, err := openIssueIntake(ctx, stopHub, &background, webhook, issuetrigger.Needs{
		Store:    store,
		Open:     issueTriggerOpener(deps.connectors),
		Sessions: runningHub,
		Seed:     sessions.Seed,
		Messages: messages,
		Language: options.languageSource(),
		Now:      clock,
		Announce: sessions.notices.fleet,
		Log:      log,
		Targets:  settings.issueTargets,
	})
	if err != nil {
		return err
	}
	schedules := newHostScheduler(store, runningHub, sessions.Seed, clock, tick, log)
	deps.schedSlot.sched = schedules
	sockets, err := serveHubSockets(ctx, options.Runtime, instID, runningHub)
	if err != nil {
		return err
	}
	devicesReleased := deviceDoors.Serve(ctx, deviceChannels{hub: runningHub})
	announceStopped := deviceDoors.Announcer().Run(ctx)
	liveStopped := make(chan struct{})
	go func() {
		defer close(liveStopped)
		<-ctx.Done()
		runningHub.stopLive()
	}()
	background.Go(func() { schedules.Run(ctx) })
	background.Go(func() { issues.Run(ctx, tick) })
	background.Go(func() { skillRepoService(store).Keep(ctx, log, skillReviewRights(store)) })
	checks := newCILoop(sessions.messages, options.languageSource(), store, sessions.notices, sessions.Seed, func(session string, notice contracts.Notice) bool { return sessions.Notify(ctx, session, notice) })
	forgeWatcher := sessionforge.NewWatcher(deps.forge, checks)
	forgeWatchStopped := make(chan struct{})
	go func() {
		defer close(forgeWatchStopped)
		forgeWatcher.Run(WithLocalOperator(ctx))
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
	for _, unfinished := range awaitStopsWithin(runningHub.teardownGrace, namedStop{name: "session PR watcher", done: forgeWatchStopped}, namedStop{name: "resume after self-restart", done: resumesStopped}, namedStop{name: "session moves", done: movesStopped}) {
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
