package host

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"runtime/debug"
	"slices"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/declaration"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/health"
	"github.com/Herrscherd/herrscher/core/keyproxy"
	"github.com/Herrscherd/herrscher/core/usage"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/runtimedir"
	"github.com/Herrscherd/herrscher/core/localized"
)

type healthInputs struct {
	daemon        health.Daemon
	keys          *keyproxy.Proxy
	live          map[string]bool
	memory        string
	accounts      accounts.Store
	compaction    compactionPolicy
	ledger        usage.Ledger
	forges        []connectors.ForgeConnection
	repo          string
	watching      bool
	now           func() time.Time
	selfTools     func() health.SelfTools
	rtk           func() health.RTK
	connectors    *connectorHost
	configIgnored []health.ConfigValue
	probes        *probeCache
	models        *ModelDiscovery

	selfToolsAnswer func(ctx context.Context, socket string) (int, error)
	interfaces      func() []uiRejection
}

type healthSource struct {
	inputs healthInputs
	ready  bool
}

type runFunc = func(ctx context.Context, deep bool) (contracts.ProbeReport, health.Facts)

var errHealthNotReady = localized.NewSentinel(clitext.HostFaultHealthNotReady, "health probes not ready")

func (s *healthSource) run(ctx context.Context, deep bool, origin string, watching bool) (health.Snapshot, error) {
	if s == nil || !s.ready {
		return health.Snapshot{}, errHealthNotReady
	}
	inputs := s.inputs
	inputs.repo = origin
	inputs.watching = watching
	return probeHealth(ctx, inputs, deep), nil
}

func probeHealth(ctx context.Context, inputs healthInputs, deep bool) health.Snapshot {
	probedAt := inputs.now()
	checks, elapsed := health.Runner{Now: inputs.now}.Run(ctx, healthProbes(inputs), deep)
	return health.Snapshot{Daemon: inputs.daemon, ProbedAt: probedAt, Elapsed: elapsed, Checks: checks, CompactStack: slices.Clone(inputs.compaction.names)}
}

func healthProbes(inputs healthInputs) []health.Probe {
	probes := []health.Probe{daemonProbe(inputs.daemon)}
	probes = append(probes, configProbes(inputs)...)
	probes = append(probes, keyProbes(inputs)...)
	probes = append(probes, inputs.probes.memoAll(gatewayProbes(inputs))...)
	probes = append(probes, inputs.probes.memoAll(backendProbes(inputs))...)
	probes = append(probes, inputs.probes.memoAll(memoryProbes(inputs.memory))...)
	probes = append(probes, forgeProbes(inputs)...)
	probes = append(probes, selfToolsProbes(inputs)...)
	probes = append(probes, uiInterfaceProbes(inputs)...)
	probes = append(probes, rtkProbes(inputs)...)
	probes = append(probes, inputs.probes.memoAll(inputs.connectors.probes())...)
	history := lastCompactions(inputs.ledger)
	return append(probes, inputs.probes.memoAll(compactionProbes(inputs.compaction.names, history, compactionKey))...)
}

func rtkProbes(inputs healthInputs) []health.Probe {
	if inputs.rtk == nil {
		return nil
	}
	facts := inputs.rtk()
	state := contracts.HealthOK
	if !facts.Present {
		state = contracts.HealthOff
	}
	return []health.Probe{{
		Check: health.Check{Group: health.GroupCore, Name: health.ServiceRTK, Facts: health.Facts{RTK: &facts}},
		Run:   reportRun(contracts.ProbeReport{State: state}),
	}}
}

func selfToolsProbes(inputs healthInputs) []health.Probe {
	if inputs.selfTools == nil {
		return nil
	}
	facts := inputs.selfTools()
	state := contracts.HealthOK
	if len(facts.Missing) > 0 {
		state = contracts.HealthDegraded
	}
	return []health.Probe{{
		Check: health.Check{Group: health.GroupCore, Name: health.ServiceSelfTools, Facts: health.Facts{SelfTools: &facts}},
		Run: func(ctx context.Context, deep bool) (contracts.ProbeReport, health.Facts) {
			if !deep || !facts.Enabled || inputs.selfToolsAnswer == nil || authz.PrincipalFrom(ctx).Session != "" {
				return contracts.ProbeReport{State: state}, health.Facts{SelfTools: &facts}
			}
			answered, err := inputs.selfToolsAnswer(ctx, inputs.daemon.Socket)
			if err != nil {
				detail := contracts.Notice{Code: contracts.CodeUnexpected, Args: []contracts.Arg{contracts.Text("Detail", err.Error())}}
				return contracts.ProbeReport{State: contracts.HealthDegraded, Detail: detail}, health.Facts{SelfTools: &facts}
			}
			measured := facts
			measured.Tools = answered
			return contracts.ProbeReport{State: state}, health.Facts{SelfTools: &measured}
		},
	}}
}

func daemonProbe(daemon health.Daemon) health.Probe {
	return health.Probe{
		Check: health.Check{Group: health.GroupCore, Name: health.ServiceDaemon, Facts: health.Facts{Socket: daemon.Socket}},
		Run:   reportRun(contracts.ProbeReport{State: contracts.HealthOK}),
	}
}

func keyProbes(inputs healthInputs) []health.Probe {
	if inputs.keys == nil {
		return nil
	}
	pools := inputs.keys.Pools(inputs.now())
	probes := make([]health.Probe, 0, len(pools)+1)
	probes = append(probes, proxyProbe(inputs.keys.Listen(), len(pools)))
	for _, pool := range pools {
		check := health.Check{
			Group: health.GroupKeys,
			Name:  pool.Provider,
			Facts: health.Facts{Listen: inputs.keys.Listen(), Pool: &health.Pool{
				Keys:       pool.Keys,
				Usable:     pool.Usable,
				LastStatus: pool.LastStatus,
				CoolingFor: pool.CoolingFor,
			}},
		}
		probes = append(probes, health.Probe{Check: check, Run: reportRun(contracts.ProbeReport{State: poolState(pool)})})
	}
	return probes
}

func proxyProbe(listen string, providers int) health.Probe {
	state := contracts.HealthOK
	if providers == 0 {
		state = contracts.HealthOff
	}
	return health.Probe{
		Check: health.Check{Group: health.GroupCore, Name: health.ServiceProxy, Facts: health.Facts{Listen: listen, Providers: providers}},
		Run:   reportRun(contracts.ProbeReport{State: state}),
	}
}

func poolState(pool keyproxy.PoolState) contracts.HealthState {
	switch {
	case pool.Keys == 0:
		return contracts.HealthOff
	case pool.Overloaded():
		return contracts.HealthDown
	case pool.Usable < pool.Keys:
		return contracts.HealthDegraded
	}
	return contracts.HealthOK
}

func gatewayProbes(inputs healthInputs) []health.Probe {
	plugins := contracts.Default.Gateways()
	probes := make([]health.Probe, 0, len(plugins))
	for index := range plugins {
		plugin := plugins[index]
		kind := plugin.Manifest.Kind
		probes = append(probes, health.Probe{
			Check: identified(health.Check{Group: health.GroupGateways, Name: kind}, plugin.Manifest),
			Run:   gatewayRun(plugin, inputs.live[kind]),
		})
	}
	return probes
}

func gatewayRun(plugin contracts.Plugin, live bool) runFunc {
	if !live {
		return reportRun(contracts.ProbeReport{State: contracts.HealthOff})
	}
	if plugin.Probe != nil {
		return pluginProbeRun(plugin.Manifest.Config, plugin.Probe, "", envx.Getenv)
	}
	return reportRun(contracts.ProbeReport{State: contracts.HealthOK})
}

func backendProbes(inputs healthInputs) []health.Probe {
	profiles, err := inputs.accounts.List()
	if err != nil {
		slog.Warn("health: account profiles unreadable", "err", err)
	}
	var probes []health.Probe
	backends := contracts.Default.Backends()
	for index := range backends {
		plugin := backends[index]
		kind := plugin.Manifest.Kind
		probes = append(probes, backendProbe(plugin, identified(health.Check{Group: health.GroupBackends, Name: kind}, plugin.Manifest), nil, inputs.models))
		for _, profile := range profiles {
			if profile.Vendor != kind {
				continue
			}
			check := identified(health.Check{
				Group:   health.GroupBackends,
				Name:    kind,
				Account: contracts.ProfileName(profile.Name),
				Default: profile.Default,
			}, plugin.Manifest)
			env, envErr := declaration.ProfileEnv(kind, profile.Dir)
			if envErr != nil {
				slog.Warn("health: profile env unavailable", "vendor", kind, "err", envErr)
				probes = append(probes, health.Probe{Check: check, Run: reportRun(profileEnvReport(envErr))})
				continue
			}
			probes = append(probes, backendProbe(plugin, check, env, inputs.models))
		}
	}
	return probes
}

func profileEnvReport(err error) contracts.ProbeReport {
	if errors.Is(err, contracts.ErrNoProfileHome) {
		return contracts.ProbeReport{State: contracts.HealthOff}
	}
	return health.Unreachable(err)
}

func identified(check health.Check, manifest contracts.Manifest) health.Check {
	check.DisplayName = manifest.DisplayName
	check.Logo = manifest.Logo
	return check
}

func backendProbe(plugin contracts.Plugin, check health.Check, env map[string]string, models *ModelDiscovery) health.Probe {
	return health.Probe{Check: check, Run: backendRun(plugin, check.Account, env, models)}
}

func backendRun(plugin contracts.Plugin, account contracts.ProfileName, env map[string]string, models *ModelDiscovery) runFunc {
	if plugin.Probe != nil {
		probe := func(ctx context.Context, access contracts.ProbeAccess) contracts.ProbeReport {
			return plugin.Probe(ctx, models.probeAccess(plugin.Manifest.Kind, access))
		}
		return pluginProbeRun(plugin.Manifest.Config, probe, account, envGetter(env))
	}
	return func(runCtx context.Context, _ bool) (contracts.ProbeReport, health.Facts) {
		return loginReport(runCtx, accounts.OSRunner, plugin.Manifest.Kind, account, env), health.Facts{}
	}
}

func envGetter(env map[string]string) func(string) string {
	return envOver(env, os.Getenv)
}

func envOver(env map[string]string, fallback func(string) string) func(string) string {
	return func(name string) string {
		if value, ok := env[name]; ok {
			return value
		}
		return fallback(name)
	}
}

func closedEnvGetter(env map[string]string) func(string) string {
	return func(name string) string {
		return env[name]
	}
}

func loginReport(ctx context.Context, run accounts.Runner, vendor string, account contracts.ProfileName, env map[string]string) contracts.ProbeReport {
	loggedIn, err := accounts.Status(ctx, run, vendor, env)
	switch {
	case errors.Is(err, accounts.ErrNoStatusCheck):
		return contracts.ProbeReport{State: contracts.HealthUnknown}
	case errors.Is(err, contracts.ErrNoProfileHome):
		return contracts.ProbeReport{State: contracts.HealthOff}
	case err != nil:
		return health.Unreachable(err)
	case !loggedIn:
		return contracts.ProbeReport{
			State:  contracts.HealthOff,
			Detail: contracts.Notice{Code: contracts.CodeHealthNotLoggedIn},
			Remedy: loginRemedy(ctx, vendor, account),
		}
	}
	return contracts.ProbeReport{State: contracts.HealthOK, Detail: contracts.Notice{Code: contracts.CodeHealthConnected}}
}

func loginRemedy(ctx context.Context, vendor string, account contracts.ProfileName) contracts.Notice {
	command := accounts.AddCommand(vendor, account)
	if account == "" {
		cmd, err := accounts.LoginCommand(ctx, vendor)
		if err != nil {
			return contracts.Notice{}
		}
		command = cmd.String()
	}
	return contracts.Notice{Code: contracts.CodeHealthRemedyRun, Args: []contracts.Arg{contracts.Text("Command", command)}}
}

func pluginProbeRun(settings []contracts.Setting, probe contracts.HealthProber, account contracts.ProfileName, getenv func(string) string) runFunc {
	return func(ctx context.Context, deep bool) (contracts.ProbeReport, health.Facts) {
		cfg, err := contracts.Resolve(settings, getenv)
		if err != nil {
			return settingsReport(err), health.Facts{}
		}
		return probe(ctx, contracts.ProbeAccess{Getenv: getenv, Account: account, Config: cfg, Deep: deep}), health.Facts{}
	}
}

func settingsReport(err error) contracts.ProbeReport {
	missing, ok := errors.AsType[*contracts.MissingSettingsError](err)
	if !ok || len(missing.Missing) == 0 {
		return health.Unreachable(err)
	}
	name, fromEnv := missingEnvName(missing.Missing[0])
	if !fromEnv {
		return health.Unreachable(err)
	}
	return contracts.ProbeReport{
		State:  contracts.HealthDown,
		Detail: contracts.Notice{Code: contracts.CodeHealthEnvMissing, Args: []contracts.Arg{contracts.Text("Name", name)}},
		Remedy: contracts.Notice{Code: contracts.CodeHealthRemedyEnvRestart, Args: []contracts.Arg{contracts.Text("Name", name)}},
	}
}

func missingEnvName(entry string) (string, bool) {
	_, name, found := strings.Cut(entry, " (set ")
	return strings.TrimSuffix(name, ")"), found
}

func reportRun(report contracts.ProbeReport) runFunc {
	return func(context.Context, bool) (contracts.ProbeReport, health.Facts) {
		return report, health.Facts{}
	}
}

func memoryProbes(live string) []health.Probe {
	memories := contracts.Default.Memories()
	probes := make([]health.Probe, 0, len(memories))
	for index := range memories {
		plugin := memories[index]
		kind := plugin.Manifest.Kind
		probes = append(probes, health.Probe{
			Check: health.Check{Group: health.GroupMemory, Name: kind},
			Run:   memoryRun(plugin, kind == live),
		})
	}
	return probes
}

func memoryRun(plugin contracts.Plugin, live bool) runFunc {
	if plugin.Probe != nil {
		return pluginProbeRun(plugin.Manifest.Config, plugin.Probe, "", os.Getenv)
	}
	state := contracts.HealthOff
	if live {
		state = contracts.HealthOK
	}
	return reportRun(contracts.ProbeReport{State: state})
}

func firstMemoryKind() string {
	memories := contracts.Default.Memories()
	for index := range memories {
		if memories[index].Memory != nil {
			return memories[index].Manifest.Kind
		}
	}
	return ""
}

func compactionProbes(names []string, history compactionHistory, keyOf func(string) *health.CompactionKey) []health.Probe {
	var probes []health.Probe
	for _, name := range names {
		check := health.Check{Group: health.GroupCompaction, Name: name, Facts: compactionCheckFacts(name, history, keyOf)}
		probes = append(probes, health.Probe{Check: check, Run: compactionRun(name)})
	}
	return probes
}

func compactionCheckFacts(name string, history compactionHistory, keyOf func(string) *health.CompactionKey) health.Facts {
	facts := health.Facts{CompactionPartial: history.readErr != nil, CompactionKey: keyOf(name)}
	if run, ok := history.last[name]; ok {
		facts.Compaction = compactionOf(run)
	} else {
		facts.CompactionUnknown = history.readErr != nil
	}
	if run, ok := history.succeeded[name]; ok {
		facts.CompactionSucceeded = compactionOf(run)
	}
	if run, ok := history.failed[name]; ok {
		facts.CompactionFailed = compactionOf(run)
	}
	return facts
}

func compactNoteKey(class string) (clitext.Key, bool) {
	switch class {
	case "compaction.bridge_gone":
		return clitext.HostFaultBridgeGone, true
	case "compaction.no_compactor_factory":
		return clitext.HealthNoteNoFactory, true
	case "compaction.nil_compactor":
		return clitext.HealthNoteNilCompactor, true
	case "compaction.no_compactor_plugin":
		return clitext.HostFaultNoCompactorPlugin, true
	case "compaction.no_history_port":
		return clitext.HealthNoteNoHistory, true
	case "compaction.history_timeout":
		return clitext.HostFaultHistoryTimeout, true
	case "compaction.compaction_timeout":
		return clitext.HostFaultCompactionTimeout, true
	case "compaction.turn_queue_full":
		return clitext.HealthNoteCompactFull, true
	case "compaction.turn_queue_full_after_send":
		return clitext.HealthNoteCompactSent, true
	case "compaction.demux_stopped":
		return clitext.HostFaultDemuxStopped, true
	case "compaction.history_too_large":
		return clitext.HealthNoteHistoryBig, true
	case "compaction.too_many_edits":
		return clitext.HostFaultTooManyEdits, true
	case unknownFailureNote:
		return clitext.HealthNoteUnknown, true
	case fellBackNote:
		return clitext.HealthNoteFellBack, true
	}
	return "", false
}

func compactionOf(run usage.LastCompaction) *health.Compaction {
	entry := &health.Compaction{At: run.At, Outcome: run.Outcome}
	if run.Note == "" {
		return entry
	}
	key, ok := compactNoteKey(run.Note)
	if !ok {
		key = clitext.HealthNoteUnknown
	}
	entry.Key = key
	return entry
}

const compactionProbeRange = usage.Range7d

type compactionHistory struct {
	last      map[string]usage.LastCompaction
	succeeded map[string]usage.LastCompaction
	failed    map[string]usage.LastCompaction
	readErr   error
}

func lastCompactions(ledger usage.Ledger) compactionHistory {
	records, err := ledger.Records(compactionProbeRange)
	if err != nil {
		slog.Warn("health: compaction ledger unreadable", "err", err)
	}
	return compactionHistory{
		last:      usage.LastCompactions(records),
		succeeded: usage.LastSucceeded(records),
		failed:    usage.LastFailed(records),
		readErr:   err,
	}
}

func compactionKey(name string) *health.CompactionKey {
	plugin, found := compactorPlugin(name)
	if !found {
		return nil
	}
	env, ok := requiredEnv(plugin.Manifest.Config)
	if !ok {
		return nil
	}
	_, present := os.LookupEnv(env)
	return &health.CompactionKey{Env: env, Present: present}
}

func requiredEnv(settings []contracts.Setting) (string, bool) {
	for index := range settings {
		if settings[index].Required && settings[index].Env != "" {
			return settings[index].Env, true
		}
	}
	return "", false
}

func compactionRun(name string) runFunc {
	plugin, found := compactorPlugin(name)
	if !found || plugin.Probe == nil {
		return reportRun(contracts.ProbeReport{State: contracts.HealthOK})
	}
	return pluginProbeRun(plugin.Manifest.Config, plugin.Probe, "", os.Getenv)
}

func compactorPlugin(name string) (contracts.Plugin, bool) {
	compactors := contracts.Default.Compactors()
	for index := range compactors {
		if compactors[index].Manifest.Kind == name {
			return compactors[index], true
		}
	}
	return contracts.Plugin{}, false
}

func newHealthInputs(messages *clitext.Messages, layout runtimedir.Layout, instanceID string, keys *keyproxy.Proxy, gws []Deps, policy compactionPolicy, partDir string, forges []connectors.ForgeConnection, log *slog.Logger) healthInputs {
	store, err := accountStore(messages, BackendRequest{})
	if err != nil {
		slog.Warn("health: account store unavailable", "err", err)
	}
	return healthInputs{
		daemon:     health.Daemon{PID: os.Getpid(), Started: time.Now(), Socket: CommandSocketPathIn(layout, instanceID), Version: daemonVersion()},
		keys:       keys,
		live:       liveKinds(gws),
		memory:     firstMemoryKind(),
		accounts:   store,
		compaction: policy,
		ledger:     usage.Ledger{Dir: usageDir(partDir), Now: time.Now, Log: log},
		now:        time.Now,
		forges:     forges,
		probes:     newProbeCache(time.Now),
	}
}

func daemonVersion() string {
	info, ok := debug.ReadBuildInfo()
	if !ok || info.Main.Version == "" {
		return "(devel)"
	}
	return info.Main.Version
}

func liveKinds(gws []Deps) map[string]bool {
	live := make(map[string]bool, len(gws))
	for _, kind := range kindsOf(gws) {
		live[kind] = true
	}
	return live
}

func (s *healthSource) bind(inputs healthInputs) {
	s.inputs = inputs
	s.ready = true
}
