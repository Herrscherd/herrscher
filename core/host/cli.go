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
	"github.com/Herrscherd/herrscher/core/internal/access/accesscmd"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpweight"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
	"github.com/Herrscherd/herrscher/core/internal/worktree/worktreecmd"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/modelcatalog/modelcmd"
	"github.com/Herrscherd/herrscher/core/service"
	"github.com/Herrscherd/herrscher/core/vault"
	"github.com/Herrscherd/herrscher/core/vault/vaultcmd"
)

type hostDeps struct {
	wt         *worktree.Worktreer
	agents     *agent.Store
	voices     *agent.Directory
	handler    *manager.Handler
	seedCoord  *coordinatorSlot
	schedSlot  *schedulerSlot
	notices    *noticeSlot
	connectors *connectorHost
	directory  *connection.Directory
	access     *connection.Access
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

func addHostedVerbs(reg *cli.Registry, sessions *sessionTable, options Options, hostState *state.State, partDir string, notices *noticeSlot, directory *connection.Directory, access *connection.Access) (*connectorHost, error) {
	hosted, err := addHostConnectorVerbs(sessions, reg, options, hostState, partDir, notices, directory, access)
	if err != nil {
		return nil, err
	}
	return hosted, accesscmd.Mount(reg, roleNeeds(reg, sessions.messages, options, hostState))
}

func addReadVerbs(reg *cli.Registry, sessions *sessionTable, options Options, hostState *state.State, notices *noticeSlot) error {
	edits := newEditLock()
	vaultNode, err := vaultcmd.Family(vaultcmd.Needs{Messages: sessions.messages, Language: options.live.Get, Console: vaultcmd.StandardConsole()})
	if err != nil {
		return err
	}
	configNode, err := configFamilyNode(sessions.messages, options.live.Get, func() string { return configPathOr(options.ConfigPath) }, edits)
	if err != nil {
		return err
	}
	envNode, err := envFamilyNode(sessions.messages, options.live.Get, daemonEnvFile, edits, notices)
	if err != nil {
		return err
	}
	settingsNode, err := settingsFamilyNode(sessions.messages, options.live.Get, daemonEnvFile, edits, contracts.Default.Plugins)
	if err != nil {
		return err
	}
	whoamiLeaf, err := whoamiNode(sessions.messages, options.operatorLanguage, hostState)
	if err != nil {
		return err
	}
	commandsLeaf, err := commandsNode(sessions.messages, options.live.Get, reg)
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
	skillVerbs, err := skillLibraryCommands(sessions.messages, options.live.Get, hostState)
	if err != nil {
		return err
	}
	skillNode, err := skillFamilyNode(sessions.messages, options.live.Get, hostState, skillVerbs...)
	if err != nil {
		return err
	}
	modelsNode, err := modelcmd.Family(modelcmd.Needs{
		Messages: sessions.messages,
		Lang:     options.live.Get,
		DiscoveryAt: func(statePath string) *modelcatalog.Discovery {
			return BridgeModelDiscovery(sessions.messages, statePath)
		},
		RefreshLimit: modelsRefreshLimit,
	})
	if err != nil {
		return err
	}
	routesLeaf, err := routesNode(options.announced)
	if err != nil {
		return err
	}
	return reg.MountNative(vaultNode, configNode, envNode, settingsNode, whoamiLeaf, commandsLeaf, healthLeaf, usageLeaf, skillNode, modelsNode, routesLeaf)
}

func mountStateFamilies(reg *cli.Registry, hdl *manager.Handler, messages *clitext.Messages, options Options, hostState *state.State, worktrees *worktree.Worktreer) error {
	inventory := worktree.NewInventory(worktree.InventoryNeeds{
		Workspaces: recordedWorkspaces{store: hostState},
		Checkouts:  worktrees,
		Log:        operatorLogger(options.Warnings),
	})
	worktreeNode, err := worktreecmd.Family(inventory, messages, options.languageSource())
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
	return reg.MountNative(worktreeNode, projectNode, setNode, serviceNode, agentNode, forgeNode)
}

func buildRegistry(ctx context.Context, deps Deps, options Options, hostState *state.State, sup *supervisor.Supervisor, instID string, extra []ContributedFamily, reg *cli.Registry, approvals *approvaldesk.Desk, sessions *sessionTable) (hostDeps, error) {
	options = withOperatorLanguage(options).withModels(sessions.messages)
	partDir := filepath.Dir(options.StatePath)
	worktrees := worktree.NewWorktreer(sessions.messages, instID)
	upCfg, cfgErr := service.DefaultConfig(sessions.messages)
	obs.LogCleanup(cfgErr)
	updater := serviceUpdater{cfg: upCfg, st: hostState, messages: sessions.messages, lang: options.languageSource()}
	agents := agent.NewStore(filepath.Join(partDir, agentsDirName))
	mcpMeasurer := mcpweight.NewMeasurer(mcpweight.InheritOnly(mcpregistry.ProbeEnvironment()...))
	applyUserBudget(agents)
	models := options.Models
	voices := agent.NewDirectory(agents, os.Environ(), operatorLogger(options.Warnings))
	keeper := mcpregistry.NewKeeper(vault.DefaultDir())
	sessions.keeper = keeper
	hdl := newManagerHandler(ctx, sessions.messages, deps, options, partDir, hostState, sup, worktrees, updater, agents, models, sessionMCPSource(mcpregistry.NewCatalog(hostState, keeper)))
	hdl.SetBotTokens(voices)
	hdl.SetKnownHost(func(name string) bool {
		_, known := hostState.FindHost(name)
		return known
	})
	wireManagerHandler(ctx, options.live.Get, options.Warnings, hdl, hostState, options.Runtime, options.sshVersion, instID, worktrees, sessions, models, options.workspaces)
	hdl.SetConnectionValidator(connectionSources{configPath: options.ConfigPath, partDir: partDir}.directory(sessions.messages, hostState).Admit)
	hdl.SetTrackedConsent(newApprovalDesk(sessions.messages, options.languageSource(), options.Warnings, hostState, agents, approvals, sessions).trackedConsent)
	warnMCPPending(options.Warnings, sessions.messages, options.live.Get, hostState)
	wireSupervisor(sup, options.Runtime, hostState, instID, sessions)
	var hosted *connectorHost
	directory := connectionSources{configPath: options.ConfigPath, partDir: partDir, families: func() []string { return hosted.familyNames() }}.directory(sessions.messages, hostState)
	access := newConnectionAccess(sessions.messages, hostState, directory, sessions, time.Now)
	seedCoord := &coordinatorSlot{}
	schedSlot := &schedulerSlot{}
	notices := &noticeSlot{}

	lot, err := addSessionVerbs(reg, sessions.messages, options.live.Get, hostState, options.Runtime, partDir, instID, approvals, sessions, access, seedCoord, models, hdl.Transcripts(), options.Warnings, operatorLogger(options.Warnings))
	if err != nil {
		return hostDeps{}, err
	}
	managerReads, err := hdl.SessionReadLeaves()
	if err != nil {
		return hostDeps{}, err
	}
	lot = append(lot, managerReads...)
	err = errors.Join(mountTerminalFamilies(reg, daemonTerminalRuns()), mountStateFamilies(reg, hdl, sessions.messages, options, hostState, worktrees))
	if err != nil {
		return hostDeps{}, err
	}
	brief := sessionBrief(hostState, sessions, options.live.Get, options.Runtime, instID, seedCoord, models, localUsageLedger(partDir, hostState, sessions.messages, options.Warnings, operatorLogger(options.Warnings)))
	var handoffFailures []error
	handoff := sessionHandoffCmd(sessionLeafNames(&handoffFailures), options.live.Get, reg, hostState, sessions, brief, hdl.PreflightAccount)
	err = errors.Join(handoffFailures...)
	if err != nil {
		return hostDeps{}, err
	}
	lot = append(lot, handoff)
	placer := newHostPlacer(sessions.messages, options.live.Get, options.Warnings, hostState, options.Runtime, options.sshVersion, instID, worktrees, func() string { return sourceVersionOf(ctx, hostState) }, options.workspaces)
	moves := newMoveRuns(ctx)
	mcpServers := newMCPRegistry(
		mcpAgents{messages: sessions.messages, lang: options.live.Get, agents: agents},
		mcpSessions{messages: sessions.messages, lang: options.live.Get, store: hostState, table: sessions, refresher: hdl},
		keeper, mcpMeasurer,
	)
	err = mountMCPFamily(reg, sessions.messages, options.live.Get, mcpServers)
	if err != nil {
		return hostDeps{}, err
	}
	lifecycle, lifecycleErr := sessionLifecycleCommands(hdl, sessions.messages, options.live.Get, options.Warnings, hostState, agents, approvals, sessions, placer, sup, partDir, moves)
	err = errors.Join(lifecycleErr, addStateCommands(reg, sessions, options, hostState, agents, approvals, access, schedSlot, seedCoord, hdl.HookApprovals, hdl, slices.Concat(lot, lifecycle), placer.accountEndFor))
	if err != nil {
		return hostDeps{}, err
	}
	err = addReadVerbs(reg, sessions, options, hostState, notices)
	if err != nil {
		return hostDeps{}, err
	}
	uiNode, uiRejected, err := uiFamilyNode(reg, contracts.Default.Plugins, func() []string { return hosted.familyNames() }, hostState, partDir, options.operatorLanguage, operatorLogger(options.Warnings))
	if err != nil {
		return hostDeps{}, err
	}
	err = reg.Mount(contracts.Native(), uiNode)
	if err != nil {
		return hostDeps{}, err
	}
	hosted, err = addHostedVerbs(reg, sessions, options, hostState, partDir, notices, directory, access)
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
	hdl.SetForges(forgeCloner{forges: hosted, store: hostState})
	localizeCommandErrors(sessions.messages, reg, hostState, options.live)
	return hostDeps{wt: worktrees, agents: agents, voices: voices, handler: hdl, seedCoord: seedCoord, schedSlot: schedSlot, notices: notices, connectors: hosted, directory: directory, access: access, moves: moves, uiRejected: uiRejected}, nil
}

func addStateCommands(reg *cli.Registry, sessions *sessionTable, options Options, hostState *state.State, agents *agent.Store, approvals *approvaldesk.Desk, access *connection.Access, schedSlot *schedulerSlot, seedCoord *coordinatorSlot, hook hookWriter, handler *manager.Handler, commands []contracts.Command, ends accountEndOf) error {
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
	if err := mountMemoryFamily(reg, sessions.messages, options.live.Get, hostState); err != nil {
		return err
	}
	if err := mountScheduleFamily(reg, sessions.messages, options.live.Get, hostState, agents, schedSlot); err != nil {
		return err
	}
	if err := mountHostFamily(reg, hostFamily{messages: sessions.messages, lang: options.live.Get, warn: options.Warnings, store: hostState, layout: options.Runtime, sshVersion: options.sshVersion}); err != nil {
		return err
	}
	if err := mountApproveFamily(reg, sessions.messages, options.live.Get, options.Warnings, hostState, agents, approvals, sessions, access, hook); err != nil {
		return err
	}
	if err := mountDeviceFamily(reg, sessions.messages, options.live.Get, hostState, time.Now, deviceListenConfigured(sessions.messages), options.announcer); err != nil {
		return err
	}
	if err := addIdentityCommands(reg, sessions, options, hostState); err != nil {
		return err
	}
	return nil
}

func addIdentityCommands(reg *cli.Registry, sessions *sessionTable, options Options, hostState *state.State) error {
	if err := mountPersonFamily(reg, personFamily{messages: sessions.messages, lang: options.live.Get, store: hostState}); err != nil {
		return err
	}
	return mountOrgFamily(reg, orgFamily{messages: sessions.messages, lang: options.live.Get, store: hostState, relay: &sessions.relay, usage: options.usage})
}

func mountContributedFamilies(messages *clitext.Messages, reg *cli.Registry, families []ContributedFamily) error {
	var refused []error
	for index := range families {
		if err := reg.Mount(contracts.PluginRoot(), families[index].Node); err != nil {
			refused = append(refused, pluginMountRefusal(messages, families[index].Kind, err))
		}
	}
	return errors.Join(refused...)
}

func pluginMountRefusal(messages *clitext.Messages, kind string, err error) error {
	if _, typed := errors.AsType[*pluginMemoryFamilyError](err); typed {
		return err
	}
	if errors.Is(err, contracts.ErrPluginFamily) {
		return &pluginKindReservedError{messages: messages, Kind: kind}
	}
	return &pluginRefusedError{Kind: kind, Reason: err}
}

func setAsideConnectorFamilies(messages *clitext.Messages, families []ContributedFamily, connectorFamilies []string) ([]ContributedFamily, error) {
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

func newManagerHandler(ctx context.Context, messages *clitext.Messages, deps Deps, options Options, partDir string, hostState *state.State, sup *supervisor.Supervisor, worktrees manager.Worktrees, updater serviceUpdater, agents *agent.Store, models *modelcatalog.Discovery, mcpSource manager.MCPSourceOf) *manager.Handler {
	options = withOperatorLanguage(options)
	launch := func(vendor, modelID, cmd string) (string, error) {
		return launchListedVendor(ctx, models, vendor, modelID, cmd)
	}
	hdl := manager.NewHandler(messages, deps.Admin, sup, worktrees, forgeCloner{}, updater, agents, hostState, options.DefaultCmd, partDir, options.DefaultGateways, func(vendor, profile string) error { return validateProfileChoice(messages, vendor, profile) }, launch, mcpSource)
	hdl.SetRemoteBackend(options.RemoteCategories[contracts.CategoryBackend])
	hdl.SetLanguage(options.live.Get())
	hdl.SetDefaultLanguage(options.DefaultLanguage)
	hdl.OnLanguageChange(options.live.set)
	return hdl
}

func wireManagerHandler(ctx context.Context, lang languageSource, warn io.Writer, hdl *manager.Handler, hostState *state.State, layout RuntimeLayout, sshVersion *runner.SSHVersion, instID string, worktrees *worktree.Worktreer, sessions *sessionTable, models *modelcatalog.Discovery, workspaces agent.Workspaces) {
	hdl.SetSeeder(sessions.attemptSeeder())
	hdl.SetSeedRefusal(sessions.refuser())
	hdl.SetWorkspaces(workspaces)
	hdl.SetHosts(newHostPlacer(sessions.messages, lang, warn, hostState, layout, sshVersion, instID, worktrees, func() string { return sourceVersionOf(ctx, hostState) }, workspaces))
	hdl.SetVendorInstalled(func(vendor string) bool {
		_, ok := declaration.Of(vendor)
		return ok
	})
	hdl.SetSessionClaim(sessions.claimTurnSlot)
	hdl.SetSessionStart(sessions.beginStart)
	hdl.SetGatewayOnly(func() bool { return modelcatalog.ResolvePolicy(envx.Getenv) == contracts.PolicyGatewayOnly })
	hdl.SetDefaultModel(envx.Getenv(modelcatalog.EnvDefaultModel))
	hdl.SetVendorDefaultModel(func(vendor string) string { return envx.Getenv(modelcatalog.VendorDefaultModelEnv(vendor)) })
	hdl.SetModelValidator(func(vendor, modelID string) error {
		return models.CheckChoice(ctx, contracts.Default.Backends(), vendor, modelID)
	})
	hdl.SetModelOwner(func(modelID string) (string, error) {
		return models.VendorOf(ctx, contracts.Default.Backends(), modelID)
	})
	hdl.SetEffortValidator(func(cmd, modelID, effort string) error {
		return models.CheckEffort(ctx, contracts.Default.Backends(), cmd, modelID, effort)
	})
	hdl.SetGateResolver(GateFor)
	if sessions != nil {
		hdl.SetWriteTracker(persistTracker{persists: sessions.persists})
	}
}

func warnMCPPending(warn io.Writer, messages *clitext.Messages, lang languageSource, hostState *state.State) {
	for _, name := range hostState.MCPPendingSessions() {
		warnCatalog(warn, messages, lang, clitext.HostWarnMCPPending, clitext.Params{clitext.ParamSession: name})
	}
}

type persistTracker struct {
	persists *persistWrites
}

func (t persistTracker) Begin() func() {
	return t.persists.begin()
}

func launchListedVendor(ctx context.Context, models *modelcatalog.Discovery, vendor, modelID, cmd string) (string, error) {
	models.EnsureListedFor(ctx, contracts.Default.Backends(), modelID)
	return launchVendor(models, vendor, modelID, cmd)
}

func launchVendor(models *modelcatalog.Discovery, vendor, modelID, cmd string) (string, error) {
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
func NewRegistry(ctx context.Context, messages *clitext.Messages, gws []Deps, options Options) (*cli.Registry, error) {
	options.sshVersion = runner.NewSSHVersion()
	lang := options.operatorLanguage()
	hostState, err := loadOperatorState(options)
	if err != nil {
		return nil, localizeStoredInstanceError(messages, lang, err)
	}
	if options.DefaultGateways == nil {
		options.DefaultGateways = kindsOf(gws)
	}
	var home *state.HomeRef
	if options.Home != nil {
		home = &state.HomeRef{ID: options.Home.ID, Type: options.Home.Type}
	}
	hostState.ApplyDefaults(home, options.Workspace, options.Source)

	announcer := stateAnnouncer{messages: messages, lang: lang, log: obs.Stderr(false), out: options.Warnings}
	instID, err := operatorInstanceID(messages, announcer, hostState, options)
	if _, invalid := errors.AsType[*storedInstanceInvalidError](err); invalid {
		return nil, localizeStoredInstanceError(messages, lang, err)
	}
	unset, instanceUnset := errors.AsType[*instanceUnsetError](err)
	if err != nil && !instanceUnset {
		return nil, LocalizeError(messages, lang, err)
	}

	self, execErr := os.Executable()
	obs.LogCleanup(execErr)
	sup := supervisor.NewSupervisor(ctx, self, options.Runtime, options.sshVersion)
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
	reg := newRegistry(messages)
	sessions := newSessionTable(messages, options.live.Get, hostState)
	approvals := newApprovals(messages, options.languageSource(), options.Warnings, hostState, sessions, reg.Index())
	deps, err := buildRegistry(ctx, Deps{Admin: adminForHome(gws, hostState.Home, terminal)}, options, hostState, sup, instID, nil, reg, approvals, sessions)
	if err != nil {
		return nil, err
	}
	texts, err := clitext.LoadHostTexts()
	if err != nil {
		return nil, err
	}
	if err := reg.Index().Check(texts); err != nil {
		return nil, err
	}
	if err := checkRoleRefusals(reg); err != nil {
		return nil, err
	}
	wireGatewayHandler(deps.handler, gws, terminal)
	if instanceUnset {
		refuseSessionWritesWithoutInstance(reg, cli.Phrase(messages.Line(lang, clitext.InstanceUnset, clitext.Params{clitext.ParamPath: unset.path}), unset))
	}
	forwardDaemonOwnedCommands(reg, options.Runtime, instID, forwarderFor(messages, options.Runtime), options.OwnsState)
	return reg, nil
}

func loadOperatorState(options Options) (*state.State, error) {
	if options.OwnsState {
		return state.LoadState(options.StatePath)
	}
	return state.ReadState(options.StatePath)
}

func refuseSessionWritesWithoutInstance(reg *cli.Registry, refusal error) {
	reg.Intercept([]string{nsSession}, func(facts contracts.Facts, next cli.Runner) cli.Runner {
		if facts.Effect == contracts.EffectRead {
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
	repo, err := sessionRepoCommands(sessions.messages, options.live.Get, hostState, filepath.Dir(options.StatePath), sessions, options.Models)
	if err != nil {
		return err
	}
	prs := newSessionPRs(sessions.messages, options.live.Get, hostState, forgeRepositoryGate(options.StatePath, hostState), openForgeSession, sessionPRForgeLimit, sessions.notices, sessions.prSightings)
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
	if err := reg.MountNative(attach); err != nil {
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

func addHostConnectorVerbs(sessions *sessionTable, reg *cli.Registry, options Options, hostState *state.State, partDir string, notices *noticeSlot, directory *connection.Directory, access *connection.Access) (*connectorHost, error) {
	hosted := newConnectorHost(sessions.messages, options.live.Get, hostState, notices, connectorServices(partDir, hostState, options.hostedConnectors(pluginFamilies(reg), sessions.messages)))
	hosted.register(reg)
	if err := mountConnectionFamily(reg, connectionFamily{messages: sessions.messages, lang: options.live.Get, store: hostState, directory: directory, relay: &sessions.relay, access: access, secrets: vaultcmd.StandardConsole(), tokens: storedTokens()}); err != nil {
		return nil, err
	}
	return hosted, nil
}

func pluginFamilies(reg *cli.Registry) []string {
	families := make(map[string]bool)
	leaves := reg.Index().Leaves()
	for index := range leaves {
		families[leaves[index].Path[0]] = true
	}
	return slices.Sorted(maps.Keys(families))
}

func admitPluginVerbs(err error, options Options, sessions *sessionTable) error {
	refusals, hard := splitPluginRefusals(err)
	for _, refusal := range refusals {
		warnPluginRefusal(options.Warnings, sessions.messages, options.languageSource(), refusal)
	}
	return hard
}

func warnPluginRefusal(out io.Writer, messages *clitext.Messages, lang languageSource, err error) {
	refused, typed := errors.AsType[*pluginRefusedError](err)
	if !typed {
		warnHostError(out, messages, lang, err)
		return
	}
	obs.LogWriteFailure(fmt.Fprintln(warningWriter(out), refused.Phrase(messages, i18n.Resolve(lang()))))
}

func isPluginRefusal(err error) bool {
	_, isReserved := errors.AsType[*pluginKindReservedError](err)
	_, isClaimed := errors.AsType[*pluginKindClaimedError](err)
	_, isMemoryFamily := errors.AsType[*pluginMemoryFamilyError](err)
	_, isRefused := errors.AsType[*pluginRefusedError](err)
	return isReserved || isClaimed || isMemoryFamily || isRefused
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
