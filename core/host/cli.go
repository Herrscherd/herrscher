package host

import (
	"context"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/mcpweight"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
	"github.com/Herrscherd/herrscher/core/service"
)

type hostDeps struct {
	wt         *worktree.Worktreer
	agents     *agent.Store
	voices     *agent.Directory
	handler    *manager.Handler
	seedCoord  *coordinatorSlot
	schedSlot  *schedulerSlot
	notices    *noticeSlot
	asks       askPluginWrites
	connectors *connectorHost
	moves      *moveRuns
	uiRejected func() []uiRejection
}

type coordinatorSlot struct {
	coord contracts.Coordinator
}

type schedulerSlot struct {
	sched scheduleRunner
}

func applyUserBudget(agents *agent.Store) {
	if n, ok := agent.UserBudgetFromEnv(os.Getenv); ok {
		agents.SetUserBudget(n)
	}
}

func addHostedVerbs(reg *cli.Registry, sessions *sessionTable, options Options, hostState *state.State, partDir string, notices *noticeSlot, extra []ContributedFamily) (*connectorHost, askPluginWrites, error) {
	hosted, err := addHostConnectorVerbs(sessions, reg, options, hostState, partDir, notices)
	if err != nil {
		return nil, nil, err
	}
	asks := pluginWritesAsked(options, extra, reg)
	return hosted, asks, mountRoleFamily(reg, roleFamily{cliMessages: sessions.cliMessages, lang: options.live.Get, store: hostState, reg: reg, asks: asks})
}

func pluginWritesAsked(options Options, extra []ContributedFamily, reg *cli.Registry) askPluginWrites {
	kinds := contributedKinds(extra)
	return asksPluginWrites(options.pluginWrites, func(family string) bool { return kinds[family] }, reg.ReadOnly)
}

func addReadVerbs(reg *cli.Registry, sessions *sessionTable, options Options, hostState *state.State, notices *noticeSlot) error {
	edits := newEditLock()
	if err := mountVaultFamily(reg, sessions.cliMessages, options.live.Get, consoleSecrets()); err != nil {
		return err
	}
	configNode, err := configFamilyNode(sessions.cliMessages, options.live.Get, func() string { return configPathOr(options.ConfigPath) }, edits)
	if err != nil {
		return err
	}
	envNode, err := envFamilyNode(sessions.cliMessages, options.live.Get, daemonEnvFile, edits, notices)
	if err != nil {
		return err
	}
	settingsNode, err := settingsFamilyNode(sessions.cliMessages, options.live.Get, daemonEnvFile, edits, contracts.Default.Plugins)
	if err != nil {
		return err
	}
	whoamiLeaf, err := whoamiNode(sessions.cliMessages, options.operatorLanguage, hostState)
	if err != nil {
		return err
	}
	commandsLeaf, err := commandsNode(sessions.cliMessages, options.live.Get, reg)
	if err != nil {
		return err
	}
	healthLeaf, err := healthNode(options.health)
	if err != nil {
		return err
	}
	usageLeaf, err := usageNode(options.usage)
	if err != nil {
		return err
	}
	skillNode, err := skillFamilyNode(sessions.messages, sessions.cliMessages, options.live.Get)
	if err != nil {
		return err
	}
	modelsNode, err := modelsFamilyNode(sessions.messages, sessions.cliMessages, options.live.Get)
	if err != nil {
		return err
	}
	routesLeaf, err := routesNode(options.announced)
	if err != nil {
		return err
	}
	return mountNative(reg, configNode, envNode, settingsNode, whoamiLeaf, commandsLeaf, healthLeaf, usageLeaf, skillNode, modelsNode, routesLeaf)
}

func mountNative(reg *cli.Registry, nodes ...contracts.TreeNode) error {
	for _, node := range nodes {
		if err := reg.Mount(contracts.Native(), node); err != nil {
			return err
		}
	}
	return nil
}

func mountStateFamilies(reg *cli.Registry, hdl *manager.Handler, messages *clitext.Messages, options Options, hostState *state.State, worktrees *worktree.Worktreer, instID string) error {
	worktreeNode, err := worktreeFamilyNode(messages, options.languageSource(), hostState, worktrees, instID, operatorLogger(options.Warnings))
	if err != nil {
		return err
	}
	projectNode, err := hdl.ProjectFamily()
	if err != nil {
		return err
	}
	setNode, err := hdl.SetFamily()
	if err != nil {
		return err
	}
	serviceNode, err := hdl.ServiceFamily()
	if err != nil {
		return err
	}
	agentNode, err := hdl.AgentFamily()
	if err != nil {
		return err
	}
	forgeNode, err := forgeFamilyNode(messages, options.languageSource(), hostState, forgeRepositoryGate(options.StatePath, hostState), openForgeSession)
	if err != nil {
		return err
	}
	return mountNative(reg, worktreeNode, projectNode, setNode, serviceNode, agentNode, forgeNode)
}

func buildRegistry(ctx context.Context, deps Deps, options Options, hostState *state.State, sup *supervisor.Supervisor, instID string, extra []ContributedFamily, reg *cli.Registry, approvals *approvalTable, sessions *sessionTable) (hostDeps, error) {
	options = withOperatorLanguage(options)
	partDir := filepath.Dir(options.StatePath)
	worktrees := worktree.NewWorktreer(sessions.cliMessages, instID)
	upCfg, cfgErr := service.DefaultConfig(sessions.cliMessages)
	logCleanup(cfgErr)
	updater := serviceUpdater{cfg: upCfg, st: hostState, messages: sessions.cliMessages, lang: options.languageSource()}
	agents := agent.NewStore(filepath.Join(partDir, agentsDirName))
	mcpMeasurer := mcpweight.NewMeasurer(mcpweight.InheritOnly(mcpregistry.ProbeEnvironment()...))
	applyUserBudget(agents)
	models := options.modelDiscovery(sessions.messages)
	voices := agent.NewDirectory(agents, os.Environ(), operatorLogger(options.Warnings))
	hdl := newManagerHandler(ctx, sessions.messages, sessions.cliMessages, deps, options, partDir, hostState, sup, worktrees, updater, agents, models)
	hdl.SetBotTokens(voices)
	hdl.SetKnownHost(func(name string) bool {
		_, known := hostState.FindHost(name)
		return known
	})
	wireManagerHandler(ctx, options.live.Get, options.Warnings, hdl, hostState, options.Runtime, instID, worktrees, sessions, models, options.workspaces)
	hdl.SetConnectionValidator(sessionConnectionValidator(sessions.messages, hostState, connectionCatalog{configPath: options.ConfigPath, partDir: partDir}))
	hdl.SetTrackedConsent(newApprovalDesk(sessions.messages, options.languageSource(), options.Warnings, hostState, agents, approvals, sessions).trackedConsent)
	warnMCPPending(options.Warnings, sessions.cliMessages, options.live.Get, hostState)
	wireSupervisor(sup, options.Runtime, hostState, instID, sessions)
	seedCoord := &coordinatorSlot{}
	schedSlot := &schedulerSlot{}
	notices := &noticeSlot{}

	err := mountManagerCommands(reg, hdl)
	if err != nil {
		return hostDeps{}, err
	}
	lot, err := addSessionVerbs(reg, sessions.cliMessages, options.live.Get, hostState, options.Runtime, partDir, instID, approvals, sessions, seedCoord, models, hdl.Transcripts(), options.Warnings, operatorLogger(options.Warnings))
	if err != nil {
		return hostDeps{}, err
	}
	managerReads, err := hdl.SessionReadLeaves()
	if err != nil {
		return hostDeps{}, err
	}
	lot = append(lot, managerReads...)
	err = errors.Join(mountTerminalFamilies(reg, options), mountStateFamilies(reg, hdl, sessions.cliMessages, options, hostState, worktrees, instID))
	if err != nil {
		return hostDeps{}, err
	}
	brief := sessionBrief(hostState, sessions, options.live.Get, options.Runtime, instID, seedCoord, models, localUsageLedger(partDir, hostState, sessions.messages, options.Warnings, operatorLogger(options.Warnings)))
	var handoffFailures []error
	handoff := sessionHandoffCmd(sessionLeafNames(&handoffFailures), sessions.cliMessages, options.live.Get, reg, hostState, sessions, brief, hdl.PreflightAccount)
	err = errors.Join(handoffFailures...)
	if err != nil {
		return hostDeps{}, err
	}
	lot = append(lot, handoff)
	placer := newHostPlacer(sessions.messages, sessions.cliMessages, options.live.Get, options.Warnings, hostState, options.Runtime, instID, worktrees, func() string { return sourceVersionOf(ctx, hostState) }, options.workspaces)
	moves := newMoveRuns(ctx)
	registry := newMCPRegistry(sessions.cliMessages, options.live.Get, hostState, mcpMeasurer.Probe, agents, hdl, hdl.MCPKeeper(), sessions.signIns)
	err = mountMCPFamily(reg, registry, mcpWeightRun(sessions.cliMessages, options.live.Get, agents, mcpMeasurer, hostState, hdl.MCPKeeper()), mcpHeaderRun(sessions.messages, hostState, hdl.MCPKeeper(), sessions))
	if err != nil {
		return hostDeps{}, err
	}
	lifecycle, lifecycleErr := sessionLifecycleCommands(hdl, sessions.cliMessages, options.live.Get, sessions.messages, options.Warnings, hostState, agents, approvals, sessions, placer, sup, partDir, moves)
	err = errors.Join(lifecycleErr, addStateCommands(reg, sessions, options, hostState, agents, approvals, schedSlot, seedCoord, hdl.HookApprovals, hdl, slices.Concat(lot, lifecycle), placer.accountEndFor))
	if err != nil {
		return hostDeps{}, err
	}
	err = addReadVerbs(reg, sessions, options, hostState, notices)
	if err != nil {
		return hostDeps{}, err
	}
	var hosted *connectorHost
	uiNode, uiRejected, err := uiFamilyNode(reg, contracts.Default.Plugins, func() []string { return hosted.familyNames() }, hostState, partDir, options.operatorLanguage, operatorLogger(options.Warnings))
	if err != nil {
		return hostDeps{}, err
	}
	err = reg.Mount(contracts.Native(), uiNode)
	if err != nil {
		return hostDeps{}, err
	}
	hosted, asks, err := addHostedVerbs(reg, sessions, options, hostState, partDir, notices, extra)
	if err != nil {
		return hostDeps{}, err
	}
	err = admitPluginVerbs(options.ContributedRefusals, options, sessions)
	if err != nil {
		return hostDeps{}, err
	}
	err = admitPluginVerbs(mountPluginMemoryCommands(reg, sessions.messages, contracts.Default.Plugins()), options, sessions)
	if err != nil {
		return hostDeps{}, err
	}
	families, claimedErr := setAsideConnectorFamilies(sessions.messages, extra, hosted.familyNames())
	err = admitPluginVerbs(claimedErr, options, sessions)
	if err != nil {
		return hostDeps{}, err
	}
	err = admitPluginVerbs(mountContributedFamilies(sessions.messages, reg, families), options, sessions)
	if err != nil {
		return hostDeps{}, err
	}
	hdl.SetForges(forgeCloner{forges: hosted})
	localizeCommandErrors(sessions.messages, sessions.cliMessages, reg, hostState, options.live)
	return hostDeps{wt: worktrees, agents: agents, voices: voices, handler: hdl, seedCoord: seedCoord, schedSlot: schedSlot, notices: notices, asks: asks, connectors: hosted, moves: moves, uiRejected: uiRejected}, nil
}

func addStateCommands(reg *cli.Registry, sessions *sessionTable, options Options, hostState *state.State, agents *agent.Store, approvals *approvalTable, schedSlot *schedulerSlot, seedCoord *coordinatorSlot, hook hookWriter, handler *manager.Handler, commands []contracts.Command, ends accountEndOf) error {
	settings, err := sessionSettingsCommands(sessions, options.live.Get, hostState, handler, ends)
	if err != nil {
		return err
	}
	settings = append(settings, commands...)
	openProject, err := handler.SessionOpenProjectLeaf()
	if err != nil {
		return err
	}
	settings = append(settings, openProject)
	if err := addCheckpointAndPRVerbs(reg, sessions, options, hostState, seedCoord, settings); err != nil {
		return err
	}
	if err := mountMemoryFamily(reg, sessions.messages, sessions.cliMessages, options.live.Get, hostState); err != nil {
		return err
	}
	if err := mountScheduleFamily(reg, sessions.messages, sessions.cliMessages, options.live.Get, hostState, agents, schedSlot); err != nil {
		return err
	}
	if err := mountHostFamily(reg, hostFamily{messages: sessions.messages, cliMessages: sessions.cliMessages, lang: options.live.Get, warn: options.Warnings, store: hostState, layout: options.Runtime}); err != nil {
		return err
	}
	if err := mountApproveFamily(reg, sessions.messages, sessions.cliMessages, options.live.Get, options.Warnings, hostState, agents, approvals, sessions, hook); err != nil {
		return err
	}
	if err := mountDeviceFamily(reg, sessions.cliMessages, options.live.Get, hostState, time.Now, deviceListenConfigured(sessions.messages), options.announcer); err != nil {
		return err
	}
	if err := addIdentityCommands(reg, sessions, options, hostState); err != nil {
		return err
	}
	return nil
}

func addIdentityCommands(reg *cli.Registry, sessions *sessionTable, options Options, hostState *state.State) error {
	if err := mountPersonFamily(reg, personFamily{messages: sessions.messages, cliMessages: sessions.cliMessages, lang: options.live.Get, store: hostState}); err != nil {
		return err
	}
	return mountOrgFamily(reg, orgFamily{messages: sessions.messages, cliMessages: sessions.cliMessages, lang: options.live.Get, store: hostState, relay: &sessions.relay, usage: options.usage})
}

func mountContributedFamilies(messages *hostMessages, reg *cli.Registry, families []ContributedFamily) error {
	var refused []error
	for index := range families {
		if err := reg.Mount(contracts.PluginRoot(), families[index].Node); err != nil {
			refused = append(refused, pluginMountRefusal(messages, families[index].Kind, err))
		}
	}
	return errors.Join(refused...)
}

func pluginMountRefusal(messages *hostMessages, kind string, err error) error {
	if _, typed := errors.AsType[*pluginMemoryFamilyError](err); typed {
		return err
	}
	if errors.Is(err, contracts.ErrPluginFamily) {
		return &pluginKindReservedError{messages: messages, Kind: kind}
	}
	return &pluginRefusedError{Kind: kind, Reason: err}
}

func setAsideConnectorFamilies(messages *hostMessages, families []ContributedFamily, connectorFamilies []string) ([]ContributedFamily, error) {
	var kept []ContributedFamily
	var refused []error
	for index := range families {
		kind := families[index].Kind
		if !slices.Contains(connectorFamilies, kind) {
			kept = append(kept, families[index])
			continue
		}
		refused = append(refused, &pluginKindClaimedError{messages: messages, Kind: kind})
	}
	return kept, errors.Join(refused...)
}

func newRegistry(messages *clitext.Messages) *cli.Registry {
	reg := cli.NewRegistry(messages)
	addListHelp(reg)
	addProjectHelp(reg)
	return reg
}

func mountManagerCommands(reg *cli.Registry, hdl *manager.Handler) error {
	managerCmds, err := hdl.Commands()
	if err != nil {
		return err
	}
	var verbs cli.Declared
	verbs.Extend(managerCmds)
	return verbs.AddTo(reg)
}

func newManagerHandler(ctx context.Context, messages *hostMessages, cliMessages *clitext.Messages, deps Deps, options Options, partDir string, hostState *state.State, sup *supervisor.Supervisor, worktrees manager.Worktrees, updater serviceUpdater, agents *agent.Store, models *ModelDiscovery) *manager.Handler {
	options = withOperatorLanguage(options)
	launch := func(vendor, modelID, cmd string) (string, error) {
		return launchListedVendor(ctx, models, vendor, modelID, cmd)
	}
	hdl := manager.NewHandler(cliMessages, deps.Admin, sup, worktrees, forgeCloner{}, updater, agents, hostState, options.DefaultCmd, partDir, options.DefaultGateways, func(vendor, profile string) error { return validateProfileChoice(messages, vendor, profile) }, launch)
	hdl.SetRemoteBackend(options.RemoteCategories[contracts.CategoryBackend])
	hdl.SetLanguage(options.live.Get())
	hdl.SetDefaultLanguage(options.DefaultLanguage)
	hdl.OnLanguageChange(options.live.set)
	return hdl
}

func wireManagerHandler(ctx context.Context, lang languageSource, warn io.Writer, hdl *manager.Handler, hostState *state.State, layout RuntimeLayout, instID string, worktrees *worktree.Worktreer, sessions *sessionTable, models *ModelDiscovery, workspaces agent.Workspaces) {
	hdl.SetSeeder(sessions.attemptSeeder())
	hdl.SetSeedRefusal(sessions.refuser())
	hdl.SetWorkspaces(workspaces)
	hdl.SetHosts(newHostPlacer(sessions.messages, sessions.cliMessages, lang, warn, hostState, layout, instID, worktrees, func() string { return sourceVersionOf(ctx, hostState) }, workspaces))
	hdl.SetVendorInstalled(func(vendor string) bool {
		_, ok := declaration.Of(vendor)
		return ok
	})
	hdl.SetSessionClaim(sessions.claimTurnSlot)
	hdl.SetSessionStart(sessions.beginStart)
	hdl.SetGatewayOnly(func() bool { return ResolvePolicy(envx.Getenv) == contracts.PolicyGatewayOnly })
	hdl.SetDefaultModel(envx.Getenv(EnvDefaultModel))
	hdl.SetVendorDefaultModel(func(vendor string) string { return envx.Getenv(VendorDefaultModelEnv(vendor)) })
	hdl.SetModelValidator(func(vendor, modelID string) error {
		return validateModelChoice(ctx, models, vendor, modelID)
	})
	hdl.SetModelOwner(func(modelID string) (string, error) {
		return modelVendor(ctx, models, modelID)
	})
	hdl.SetEffortValidator(func(cmd, modelID, effort string) error {
		return validateEffortChoice(ctx, models, cmd, modelID, effort)
	})
	hdl.SetGateResolver(GateFor)
	if sessions != nil {
		hdl.SetWriteTracker(persistTracker{persists: sessions.persists})
	}
}

func warnMCPPending(warn io.Writer, cliMessages *clitext.Messages, lang languageSource, hostState *state.State) {
	for _, name := range hostState.MCPPendingSessions() {
		warnCatalog(warn, cliMessages, lang, clitext.HostWarnMCPPending, clitext.Params{clitext.ParamSession: name})
	}
}

type persistTracker struct {
	persists *persistWrites
}

func (t persistTracker) Begin() func() {
	return t.persists.begin()
}

func launchListedVendor(ctx context.Context, models *ModelDiscovery, vendor, modelID, cmd string) (string, error) {
	models.ensureListedFor(ctx, contracts.Default.Backends(), modelID)
	return launchVendor(models, vendor, modelID, cmd)
}

func launchVendor(models *ModelDiscovery, vendor, modelID, cmd string) (string, error) {
	plugins := contracts.Default.Backends()
	chosen, _, err := chooseVendor(vendor, cmd, modelID, plugins, models)
	if err != nil {
		return "", err
	}
	if chosen != "" {
		return chosen, nil
	}
	plugin, err := selectBackend("", plugins)
	if err != nil {
		return "", err
	}
	return plugin.Manifest.Kind, nil
}

func validateModelChoice(ctx context.Context, models *ModelDiscovery, vendor, modelID string) error {
	models.ensureListedFor(ctx, contracts.Default.Backends(), modelID)
	entry, err := LookupModel(contracts.Default.Backends(), ResolvePolicy(envx.Getenv), models.Sources(), modelID)
	if err != nil {
		return err
	}
	if vendor != "" && vendor != entry.Vendor {
		return &modelBackendMismatchError{Model: modelID, Owner: entry.Vendor, Requested: vendor}
	}
	return nil
}

func modelVendor(ctx context.Context, models *ModelDiscovery, modelID string) (string, error) {
	models.ensureListedFor(ctx, contracts.Default.Backends(), modelID)
	entry, err := LookupModel(contracts.Default.Backends(), ResolvePolicy(envx.Getenv), models.Sources(), modelID)
	if err != nil {
		return "", err
	}
	return entry.Vendor, nil
}

func validateEffortChoice(ctx context.Context, models *ModelDiscovery, cmd, modelID, effort string) error {
	models.ensureListedFor(ctx, contracts.Default.Backends(), modelID)
	return validateEffortWith(contracts.Default.Backends(), ResolvePolicy(envx.Getenv), models.Sources(), cmd, modelID, effort)
}

func validateEffortWith(plugins []contracts.Plugin, policy contracts.RoutePolicy, sources Sources, cmd, modelID, effort string) error {
	if invocationFlag(cmd, "--effort") != "" {
		return &effortAlreadySetError{}
	}
	if modelID == "" {
		return &effortNeedsModelError{Effort: effort}
	}
	entry, err := LookupModel(plugins, policy, sources, modelID)
	if err != nil {
		return err
	}
	if !slices.Contains(entry.Efforts, effort) {
		return &unsupportedEffortError{Model: modelID, Effort: effort, Offered: entry.Efforts}
	}
	return nil
}

func wireSupervisor(sup *supervisor.Supervisor, layout RuntimeLayout, store *state.State, instID string, sessions *sessionTable) {
	sup.SetInstanceID(instID)
	sup.SetCommandSocket(func(session string) string { return SessionCommandSocketPathIn(layout, instID, session) })
	sup.SetSessionToken(sessions.issueToken)
	sup.SetHostLookup(func(name string) (supervisor.Placement, bool) {
		host, ok := store.FindHost(name)
		if !ok {
			return supervisor.Placement{}, false
		}
		return supervisor.Placement{SSH: host.SSH, Bin: host.Bin, HostKey: host.HostKey, KnownHosts: host.KnownHosts, BinSHA256: host.BinSHA256}, true
	})
	sup.SetGateResolver(func(vendor string) string {
		grain, _ := GateFor(vendor)
		return grain
	})
}

// NewRegistry builds the operator CLI registry: it loads its own state +
// supervisor (the operator invocation is a short-lived process) and registers
// the session/service handler's commands. The returned registry dispatches argv
// (see core/cli).
//
// It takes every built gateway set rather than one, for the same reason RunHub
// does: which admin a session channel is minted on is a question about the set:
// the home's owner for a normal session, the terminal gateway for a
// terminal-only one. One set can only ever answer the first.
func NewRegistry(ctx context.Context, cliMessages *clitext.Messages, hostMessages *Messages, gws []Deps, options Options) (*cli.Registry, error) {
	messages := hostMessages.owner
	lang := options.operatorLanguage()
	hostState, err := loadOperatorState(options)
	if err != nil {
		return nil, localizeStoredInstanceError(cliMessages, lang, err)
	}
	if options.DefaultGateways == nil {
		options.DefaultGateways = kindsOf(gws)
	}
	var home *state.HomeRef
	if options.Home != nil {
		home = &state.HomeRef{ID: options.Home.ID, Type: options.Home.Type}
	}
	hostState.ApplyDefaults(home, options.Workspace, options.Source)

	announcer := stateAnnouncer{cliMessages: cliMessages, lang: lang, log: obs.Stderr(false), out: options.Warnings}
	instID, err := operatorInstanceID(messages, announcer, hostState, options)
	if _, invalid := errors.AsType[*storedInstanceInvalidError](err); invalid {
		return nil, localizeStoredInstanceError(cliMessages, lang, err)
	}
	unset, instanceUnset := errors.AsType[*instanceUnsetError](err)
	if err != nil && !instanceUnset {
		return nil, localizeHostError(messages, cliMessages, lang, err)
	}

	self, execErr := os.Executable()
	logCleanup(execErr)
	sup := supervisor.NewSupervisor(ctx, self, options.Runtime, messages.sshVersion)
	sup.SetStatePath(options.StatePath)
	sup.SetBridgeEnv(append(GatewayEnvPairs(), AnnounceKeyEnvPairs()...))
	sup.SetRemoteBridgeEnv(remoteBridgeEnvNames())
	cfg, err := loadHubConfig(messages, options.ConfigPath)
	if err != nil {
		return nil, err
	}
	options.workspaces = selfToolsWorkspaces(envx.Getenv, cfg)
	options.pluginWrites = resolvePluginWrites(envx.Getenv, cfg).policy
	terminal := newTerminalChannelAdmin()
	reg := newRegistry(cliMessages)
	deps, err := buildRegistry(ctx, Deps{Admin: adminForHome(gws, hostState.Home, terminal)}, options, hostState, sup, instID, nil, reg, newApprovalTable(options.Warnings, reg).withLedger(hostState).withMessages(messages, options.languageSource()), newSessionTable(messages, cliMessages, options.live.Get, hostState))
	if err != nil {
		return nil, err
	}
	texts, err := clitext.LoadHostTexts()
	if err != nil {
		return nil, err
	}
	if err := reg.Index().Check(authz.LegacyPaths(), texts); err != nil {
		return nil, err
	}
	if err := checkRoleRefusals(reg); err != nil {
		return nil, err
	}
	wireGatewayHandler(deps.handler, gws, terminal)
	if instanceUnset {
		refuseSessionWritesWithoutInstance(reg, localizedHostError{text: renderText(cliMessages, lang, clitext.InstanceUnset, clitext.Params{clitext.ParamPath: unset.path}), cause: unset})
	}
	forwardDaemonOwnedCommands(reg, options.Runtime, instID, forwarderFor(messages, options.Runtime), options.OwnsState)
	return reg, nil
}

func mountTerminalFamilies(reg *cli.Registry, options Options) error {
	runs := terminalRunsOf(options)
	if err := ValidateTerminalRuns(runs); err != nil {
		return err
	}
	account, err := accountFamilyNode(runs)
	if err != nil {
		return err
	}
	connectNode, err := connectFamilyNode(options)
	if err != nil {
		return err
	}
	proxyNode, err := proxyFamilyNode(runs)
	if err != nil {
		return err
	}
	setupNode, err := setupFamilyNode(options)
	if err != nil {
		return err
	}
	pluginNode, err := pluginFamilyNode(options)
	if err != nil {
		return err
	}
	return mountNative(reg, account, connectNode, proxyNode, setupNode, pluginNode)
}

// RootTerminalFamilies names the terminal families the root registry runs locally.
func RootTerminalFamilies() []string {
	return []string{nsAccount, nsConnect, nsProxy, nsSetup, nsPlugin}
}

func loadOperatorState(options Options) (*state.State, error) {
	if options.OwnsState {
		return state.LoadState(options.StatePath)
	}
	return state.ReadState(options.StatePath)
}

func refuseSessionWritesWithoutInstance(reg *cli.Registry, refusal error) {
	index := reg.Index()
	reg.Intercept([]string{nsSession}, func(cmd contracts.Cmd, next cli.Runner) cli.Runner {
		if !commandRouteOf(index, cmd.Path, cmd.ReadOnly).writes {
			return next
		}
		return func(context.Context, contracts.Input) (contracts.Result, error) {
			return contracts.Result{}, refusal
		}
	})
}

func memoryKinds() []contracts.NodeKind {
	return []contracts.NodeKind{
		contracts.KindOrganization, contracts.KindProject, contracts.KindRepo,
		contracts.KindServer, contracts.KindArchitecture, contracts.KindProduction,
		contracts.KindSession, contracts.KindDecision, contracts.KindUser,
		contracts.KindAgent, contracts.KindDomain,
	}
}

func memoryKindAllowed(kind contracts.NodeKind) bool {
	return slices.Contains(memoryKinds(), kind)
}

func addCheckpointAndPRVerbs(reg *cli.Registry, sessions *sessionTable, options Options, hostState *state.State, seedCoord *coordinatorSlot, commands []contracts.Command) error {
	repo, err := sessionRepoCommands(sessions.cliMessages, options.live.Get, hostState, filepath.Dir(options.StatePath), sessions, options.modelDiscovery(sessions.messages))
	if err != nil {
		return err
	}
	prs := newSessionPRs(sessions.cliMessages, options.live.Get, hostState, forgeRepositoryGate(options.StatePath, hostState), openForgeSession, sessionPRForgeLimit, sessions.notices, sessions.prSightings)
	prs.reviews = sessions.reviewLoopFor()
	prs.coord = seedCoord
	forge, err := prs.commands()
	if err != nil {
		return err
	}
	end, err := prs.endCommand(reg)
	if err != nil {
		return err
	}
	watch, err := sessionWatchNode(sessions.messages, hostState, sessions.journal)
	if err != nil {
		return err
	}
	attach, err := attachNode(sessions.messages, hostState, sessions.journal)
	if err != nil {
		return err
	}
	if err := mountNative(reg, attach); err != nil {
		return err
	}
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	adopt := sessionAdoptSalonVerb(name, hostState, sessions)
	if len(failures) > 0 {
		return errors.Join(failures...)
	}
	return mountSessionFamily(reg, append(slices.Concat(repo, forge, commands), watch, end, adopt)...)
}

func addHostConnectorVerbs(sessions *sessionTable, reg *cli.Registry, options Options, hostState *state.State, partDir string, notices *noticeSlot) (*connectorHost, error) {
	hosted := newConnectorHost(sessions.messages, sessions.cliMessages, options.live.Get, hostState, partDir, notices, options.hostedConnectors(pluginFamilies(reg), sessions.cliMessages))
	hosted.register(reg)
	catalog := connectionCatalog{configPath: options.ConfigPath, partDir: partDir, families: hosted.familyNames()}
	sessions.liveness = catalog.liveness(sessions.messages)
	if err := mountConnectionFamily(reg, connectionFamily{messages: sessions.messages, cliMessages: sessions.cliMessages, lang: options.live.Get, store: hostState, catalog: catalog, relay: &sessions.relay, sessions: sessions, secrets: consoleSecrets(), tokens: defaultConnectionTokens()}); err != nil {
		return nil, err
	}
	return hosted, nil
}

func pluginFamilies(reg *cli.Registry) []string {
	return slices.Sorted(maps.Keys(reg.Families()))
}

func admitPluginVerbs(err error, options Options, sessions *sessionTable) error {
	refusals, hard := splitPluginRefusals(err)
	for _, refusal := range refusals {
		warnPluginRefusal(options.Warnings, sessions.messages, sessions.cliMessages, options.languageSource(), refusal)
	}
	return hard
}

func warnPluginRefusal(out io.Writer, messages *hostMessages, cliMessages *clitext.Messages, lang languageSource, err error) {
	refused, typed := errors.AsType[*pluginRefusedError](err)
	if !typed {
		warnHostError(out, messages, cliMessages, lang, err)
		return
	}
	logWriteFailure(fmt.Fprintln(warningWriter(out), refused.render(messages, i18n.Resolve(lang()))))
}

func isPluginRefusal(err error) bool {
	_, isOverlap := errors.AsType[*pluginPathOverlapError](err)
	_, isReserved := errors.AsType[*pluginKindReservedError](err)
	_, isClaimed := errors.AsType[*pluginKindClaimedError](err)
	_, isMemoryFamily := errors.AsType[*pluginMemoryFamilyError](err)
	_, isRefused := errors.AsType[*pluginRefusedError](err)
	return isOverlap || isReserved || isClaimed || isMemoryFamily || isRefused
}

func splitPluginRefusals(err error) ([]error, error) {
	if err == nil {
		return nil, nil
	}
	joined, isJoin := err.(interface{ Unwrap() []error })
	if !isJoin {
		if isPluginRefusal(err) {
			return []error{err}, nil
		}
		return nil, err
	}
	var refusals, hard []error
	for _, branch := range joined.Unwrap() {
		branchRefusals, branchHard := splitPluginRefusals(branch)
		refusals = append(refusals, branchRefusals...)
		hard = append(hard, branchHard)
	}
	return refusals, errors.Join(hard...)
}
