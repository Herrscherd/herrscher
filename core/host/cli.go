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
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/daemonlink"
	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/health/healthcmd"
	"github.com/Herrscherd/herrscher/core/instance"
	"github.com/Herrscherd/herrscher/core/internal/access/accesscmd"
	"github.com/Herrscherd/herrscher/core/internal/access/whoamicmd"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/provision"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/consent"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/connection/hosted"
	"github.com/Herrscherd/herrscher/core/internal/connection/launchenv"
	"github.com/Herrscherd/herrscher/core/internal/devices/devicescmd"
	"github.com/Herrscherd/herrscher/core/internal/eventjournal"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/healthcheck"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpweight"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/session/account"
	"github.com/Herrscherd/herrscher/core/internal/session/board"
	"github.com/Herrscherd/herrscher/core/internal/session/budget"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/forgecmd"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove/relocation"
	"github.com/Herrscherd/herrscher/core/internal/settings"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/accessview"
	"github.com/Herrscherd/herrscher/core/internal/state/hostview"
	"github.com/Herrscherd/herrscher/core/internal/state/provisionview"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionview"
	"github.com/Herrscherd/herrscher/core/internal/state/workplaceview"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/internal/warnsink"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
	"github.com/Herrscherd/herrscher/core/internal/worktree/worktreecmd"
	"github.com/Herrscherd/herrscher/core/language"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/modelcatalog/modelcmd"
	"github.com/Herrscherd/herrscher/core/service"
	"github.com/Herrscherd/herrscher/core/service/servicecmd"
	"github.com/Herrscherd/herrscher/core/startupsecret"
	"github.com/Herrscherd/herrscher/core/terminalcmd"
	"github.com/Herrscherd/herrscher/core/usage/usagecmd"
	"github.com/Herrscherd/herrscher/core/vault"
	"github.com/Herrscherd/herrscher/core/vault/vaultcmd"
)

type hostDeps struct {
	wt         *worktree.Worktreer
	agents     *agent.Store
	voices     *agent.Directory
	asked      *consent.Broker
	lifecycle  sessioncmd.LifecycleNeeds
	announced  gatewayNotices
	folders    *provision.Desk
	homes      *home.Desk
	seedCoord  *coordinatorSlot
	forge      *sessionforge.Desk
	schedSlot  *schedulerSlot
	infos      *sessionview.Infos
	notices    *noticeSlot
	connectors hostedConnectors
	directory  *connection.Directory
	access     *connection.Access
	moves      *relocation.Mover
	budget     *budget.Budget
	uiRejected func() []healthcheck.RejectedInterface
}

func applyUserBudget(agents *agent.Store) {
	if n, ok := agent.UserBudgetFromEnv(os.Getenv); ok {
		agents.SetUserBudget(n)
	}
}

func addHostedVerbs(reg *cli.Registry, sessions *sessionTable, options Options, hostState *state.State, partDir string, notices *noticeSlot, directory *connection.Directory, access *connection.Access) (hostedConnectors, error) {
	carried, err := addHostConnectorVerbs(sessions, reg, options, hostState, partDir, notices, directory, access)
	if err != nil {
		return hostedConnectors{}, err
	}
	return carried, accesscmd.Mount(reg, roleNeeds(reg, sessions.messages, options, hostState))
}

func addReadVerbs(reg *cli.Registry, sessions *sessionTable, options Options, hostState *state.State, notices *noticeSlot, daemon *settings.Daemon) error {
	vaultNode, err := vaultcmd.Family(vaultcmd.Needs{Messages: sessions.messages, Language: options.live.Get, Console: vaultcmd.StandardConsole()})
	if err != nil {
		return err
	}
	err = mountSettings(reg, sessions.messages, options.live.Get, daemonSettings(options.ConfigPath), notices, daemon)
	if err != nil {
		return err
	}
	whoamiLeaf, err := whoamicmd.Command(whoamicmd.Needs{Messages: sessions.messages, Language: options.operatorLanguage, Whois: accessview.Of(hostState).Whois})
	if err != nil {
		return err
	}
	commandsLeaf, err := commandsNode(sessions.messages, options.live.Get, reg)
	if err != nil {
		return err
	}
	healthLeaf, err := healthcmd.Leaf(options.health.check)
	if err != nil {
		return err
	}
	usageLeaf, err := usagecmd.Leaf(options.usage.Report)
	if err != nil {
		return err
	}
	skillNode, err := skillFamily(sessions.messages, options.live.Get, hostState, sessions.memories)
	if err != nil {
		return err
	}
	modelsNode, err := modelcmd.Family(modelcmd.Needs{
		Messages: sessions.messages,
		Lang:     options.live.Get,
		DiscoveryAt: func(statePath string) *modelcatalog.Discovery {
			return BridgeModelDiscovery(sessions.messages, statePath)
		},
		RefreshLimit:   modelsRefreshLimit,
		BackendEnabled: options.backendEnabled(),
	})
	if err != nil {
		return err
	}
	routesLeaf, err := devicescmd.Routes(options.deviceRoutes)
	if err != nil {
		return err
	}
	return reg.MountNative(vaultNode, whoamiLeaf, commandsLeaf, healthLeaf, usageLeaf, skillNode, modelsNode, routesLeaf)
}

func mountStateFamilies(reg *cli.Registry, messages *clitext.Messages, options Options, hostState *state.State, inventory *worktree.Inventory, remotes worktree.Remotes, desk *sessionforge.Desk, daemon service.Daemon, projectService *projects.Projects) error {
	worktreeNode, err := worktreecmd.Family(inventory, remotes, worktreeRules{projects: projectService}, messages, options.languageSource())
	if err != nil {
		return err
	}
	serviceNode, err := servicecmd.Family(servicecmd.Needs{Messages: messages, Language: options.languageSource(), Daemon: daemon})
	if err != nil {
		return err
	}
	forgeNode, err := forgecmd.Family(forgeNeeds(messages, options.languageSource(), hostState, desk, reg))
	if err != nil {
		return err
	}
	return reg.MountNative(worktreeNode, serviceNode, forgeNode)
}

func buildRegistry(ctx context.Context, admins channelAdmins, options Options, hostState *state.State, sup *supervisor.Supervisor, instID string, extra []ContributedFamily, reg *cli.Registry, approvals *approvaldesk.Desk, sessions *sessionTable) (hostDeps, error) {
	options = withOperatorLanguage(options).withModels(sessions.messages)
	partDir := filepath.Dir(options.StatePath)
	worktrees := worktree.NewWorktreer(sessions.messages, instID)
	serviceConfig, cfgErr := ServiceConfig(sessions.messages)
	obs.LogCleanup(cfgErr)
	daemon := service.Installed{Config: serviceConfig, Source: hostState.SourceDir, Messages: sessions.messages, Language: options.languageSource()}
	agents := agent.NewStore(filepath.Join(partDir, agentsDirName))
	mcpMeasurer := mcpweight.NewMeasurer(mcpweight.InheritOnly(mcpregistry.ProbeEnvironment()...))
	applyUserBudget(agents)
	models := options.Models
	voices := agent.NewDirectory(agents, os.Environ(), operatorLogger(options.Warnings))
	keeper := mcpregistry.NewKeeper(vault.DefaultDir())
	sessions.keeper = keeper
	sessions.memories = options.memorySource(sessions.messages)
	folds := transcripts.NewCache(operatorLogger(options.Warnings))
	var carried hostedConnectors
	directory := connectionSources{configPath: options.ConfigPath, partDir: partDir, families: func() []string { return carried.families.Names() }}.directory(sessions.messages, hostState)
	placer := newHostPlacer(sessions.messages, hostState, hostview.NewPlacement(hostState, hostDialer(sessions.messages, options.live.Get, options.Warnings, options.Runtime, options.sshVersion), func() string { return sourceVersionOf(ctx, hostState) }), instID, worktrees, options.workspaces)
	chooser := newLaunchChooser(launchAssembly{
		messages:       sessions.messages,
		store:          hostState,
		agents:         agents,
		models:         models,
		placer:         placer,
		connections:    connectionSources{configPath: options.ConfigPath, partDir: partDir}.directory(sessions.messages, hostState),
		backendEnabled: options.backendEnabled(),
		outage:         launchenv.NewOutage(options.keys, time.Now),
		fallback:       options.fallback,
		defaultCmd:     options.DefaultCmd,
		warnings:       options.Warnings,
	})
	homes := admins.desk(sessions.messages)
	asked := newConsent(sessions.messages, options.languageSource(), options.Warnings, hostState, agents, approvals)
	folders := provision.New(provision.Needs{
		Agents:     agents,
		Sessions:   provisionview.Sessions{Store: hostState, Vendors: chooser, Gated: approval.Gates(ungatedBackend).Gated},
		Hosts:      placer,
		Source:     sessionMCPSource(mcpregistry.NewCatalog(hostState, keeper)),
		Workspaces: options.workspaces,
		Consent:    asked.AllowsTracked,
		Messages:   sessions.messages,
		Language:   options.live.Get,
		Log:        operatorLogger(options.Warnings),
	})
	places := newWorkplaces(workplaceAssembly{
		store:    hostState,
		hosts:    placer,
		forge:    forgeCloner{forges: func() *hosted.Families { return carried.families }, store: hostState},
		warnings: options.Warnings,
	})
	warnMCPPending(options.Warnings, sessions.messages, options.live.Get, hostState)
	wireSupervisor(sup, options.Runtime, hostState, instID, sessions)
	infos := sessionview.NewInfos(sessionview.InfoNeeds{
		Store:      hostState,
		Tallies:    folds,
		Journals:   partDir,
		Branches:   worktrees,
		Compaction: sessions.compaction,
		Windows:    windowsOfSessions(models),
		Log:        hostState.Log(),
	})
	access := newConnectionAccess(sessions.messages, hostState, directory, sessions, infos.LastActivity, time.Now)
	seedCoord := &coordinatorSlot{}
	inventory := worktree.NewInventory(worktree.InventoryNeeds{
		Workspaces: workplaceview.Workspaces{Store: hostState},
		Checkouts:  worktrees,
		Log:        operatorLogger(options.Warnings),
	})
	desk := newForgeDesk(sessions, options, hostState, seedCoord)
	sessions.mentionReads = desk
	announced := newGatewayNotices(sessions.gateways, sessions.notices).withQuiet(sessions.quiet)
	living := newLifecycleNeeds(sessions.messages, options.live.Get, newLifecycleDesk(ctx, lifecycleAssembly{
		messages:   sessions.messages,
		options:    options,
		store:      hostState,
		sessions:   sessions,
		supervisor: sup,
		hosts:      placer,
		agents:     agents,
		folders:    folders,
		folds:      folds,
		forge:      desk,
		homes:      homes,
		places:     places,
		launches:   chooser,
		notices:    announced,
		warnings:   options.Warnings,
	}))
	schedSlot := &schedulerSlot{}
	notices := &noticeSlot{}

	oneShots := oneShotDesk{
		sessions: sessions,
		store:    hostState,
		layout:   options.Runtime,
		instID:   instID,
		forward:  func() seedCommandForwarder { return seedCoord.seedForwarder(options.Runtime) },
		models:   models,
		ledger:   localUsageLedger(partDir, hostState, sessions.messages, options.Warnings, operatorLogger(options.Warnings)),
	}
	lot, err := addSessionVerbs(reg, sessions.messages, options.live.Get, hostState, approvals, sessions, access, seedCoord, oneShots, options.Warnings)
	if err != nil {
		return hostDeps{}, err
	}
	recorded := sessionview.New(sessionview.Needs{
		Store:        hostState,
		Tallies:      folds,
		Journals:     partDir,
		Branches:     worktrees,
		Turns:        sessions,
		Coordination: seedCoord.view,
		Channel:      func(session state.Session) string { return homes.Shown(session.Conversation()) },
		Log:          operatorLogger(options.Warnings),
	})
	followers := newFollowers(hostState, sessions, homes, options.live.Get, operatorLogger(options.Warnings))
	looks := board.NewSeen(time.Now)
	sessionBoard := sessionview.NewBoard(sessionview.BoardNeeds{
		Store:    hostState,
		Tallies:  folds,
		Journals: partDir,
		Branches: worktrees,
		Working:  sessions.Working,
		Waiting:  waitingSessions(approvals),
		SeenAt:   looks.Since,
	})
	recordedLeaves, err := namedSessionLeaves(func(name func(string) contracts.Name) []contracts.Command {
		return slices.Concat(
			sessioncmd.Reads(name, sessioncmd.ReadNeeds{Messages: sessions.messages, Language: options.live.Get, Roster: recorded, Conversations: recorded}),
			sessioncmd.Follows(name, sessioncmd.FollowNeeds{Messages: sessions.messages, Language: options.live.Get, Followers: followers}),
			sessioncmd.BoardCommands(name, sessioncmd.BoardNeeds{Language: options.live.Get, Infos: infos, Board: sessionBoard, Looks: looks}),
			[]contracts.Command{
				sessioncmd.Context(name("context"), steerNeeds(sessions.messages, options.live.Get, hostState, sessions)),
				sessioncmd.Watch(name, watchNeeds(sessions.messages, hostState, sessions.journal)),
			},
		)
	})
	if err != nil {
		return hostDeps{}, err
	}
	lot = append(lot, recordedLeaves...)
	projectService := newProjects(projectHost{messages: sessions.messages, lang: options.live.Get, store: hostState, writes: sessions.persists})
	err = errors.Join(
		terminalcmd.Mount(reg, daemonRuns(AccountNeeds(sessions.messages, options.live.Get, options.usage))),
		mountStateFamilies(reg, sessions.messages, options, hostState, inventory, hostview.Remotes{Placer: placer}, desk, daemon, projectService),
		mountAgents(ctx, reg, agentHost{messages: sessions.messages, lang: options.languageSource(), warnings: options.Warnings, store: hostState, agents: agents, voices: voices, models: models, gateways: options.gatewayKinds, memory: sessions.memories, partDir: partDir, approvals: approvals, day: options.usage.DaySpend, mcpServers: agentMCPServers(mcpregistry.NewCatalog(hostState, keeper))}),
	)
	if err != nil {
		return hostDeps{}, err
	}
	var handoffFailures []error
	handoff := sessionHandoffCmd(sessionLeafNames(&handoffFailures), handoverAssembly{
		lang:         options.live.Get,
		reg:          reg,
		store:        hostState,
		sessions:     sessions,
		ask:          oneShots.brief,
		checkAccount: living.CheckPayment,
	})
	err = errors.Join(handoffFailures...)
	if err != nil {
		return hostDeps{}, err
	}
	lot = append(lot, handoff)
	hostDesk := newHostDesk(sessions.messages, options, hostState)
	moves := newSessionMover(ctx, moveAssembly{messages: sessions.messages, lang: options.live.Get, store: hostState, sessions: sessions, supervisor: sup, placer: placer, accounts: hostDesk, partDir: partDir, approvals: approvals})
	mcpServers := newMCPRegistry(
		mcpAgents{messages: sessions.messages, lang: options.live.Get, agents: agents},
		mcpSessions{messages: sessions.messages, lang: options.live.Get, store: hostState, table: sessions, refresher: folders},
		keeper, mcpMeasurer,
	)
	err = mountMCPFamily(reg, sessions.messages, options.live.Get, mcpServers)
	if err != nil {
		return hostDeps{}, err
	}
	accountDesk := newAccountDesk(sessions.messages, hostState, sessions, placer)
	budgets := newSessionBudget(hostState, sessions, sessionstore.Spending{Store: hostState, Tallies: folds, Journals: partDir, Day: options.usage.DaySpend}, operatorLogger(options.Warnings))
	lifecycle, lifecycleErr := sessionLifecycleCommands(living, sessions.messages, options.live.Get, hostState, asked, sessions, moves)
	err = errors.Join(lifecycleErr, addStateCommands(reg, sessions, options, hostState, agents, approvals, asked, access, schedSlot, desk, hostDesk, living, slices.Concat(lot, lifecycle), accountDesk, budgets))
	if err != nil {
		return hostDeps{}, err
	}
	err = addReadVerbs(reg, sessions, options, hostState, notices, newDaemonChoices(admins.home, options, hostState, sessions.persists))
	if err != nil {
		return hostDeps{}, err
	}
	interfaces, err := mountUI(reg, options, hostState, partDir, func() []string { return carried.families.Names() })
	if err != nil {
		return hostDeps{}, err
	}
	carried, err = addHostedVerbs(reg, sessions, options, hostState, partDir, notices, directory, access)
	if err != nil {
		return hostDeps{}, err
	}
	err = admitPluginVerbs(options.ContributedRefusals, options, sessions)
	if err != nil {
		return hostDeps{}, err
	}
	err = admitPluginVerbs(mountPluginMemoryCommands(reg, sessions.messages, contracts.Default.Plugins(), sessions.memories), options, sessions)
	if err != nil {
		return hostDeps{}, err
	}
	families, claimedErr := setAsideConnectorFamilies(sessions.messages, extra, carried.families.Names())
	err = admitPluginVerbs(claimedErr, options, sessions)
	if err != nil {
		return hostDeps{}, err
	}
	err = admitPluginVerbs(mountContributedFamilies(sessions.messages, reg, families), options, sessions)
	if err != nil {
		return hostDeps{}, err
	}
	localizeCommandErrors(sessions.messages, reg, hostState, options.live)
	return hostDeps{wt: worktrees, agents: agents, voices: voices, asked: asked, lifecycle: living, announced: announced, folders: folders, homes: homes, seedCoord: seedCoord, forge: desk, schedSlot: schedSlot, infos: infos, notices: notices, connectors: carried, directory: directory, access: access, moves: moves, budget: budgets, uiRejected: rejectedInterfaces(interfaces)}, nil
}

func addStateCommands(reg *cli.Registry, sessions *sessionTable, options Options, hostState *state.State, agents *agent.Store, approvals *approvaldesk.Desk, asked *consent.Broker, access *connection.Access, schedSlot *schedulerSlot, desk *sessionforge.Desk, hosts *fleet.Desk, living sessioncmd.LifecycleNeeds, commands []contracts.Command, accountDesk *account.Desk, budgets *budget.Budget) error {
	leaves, err := sessionSettingsCommands(sessions, options.live.Get, hostState, living, accountDesk, budgets)
	if err != nil {
		return err
	}
	leaves = append(leaves, commands...)
	var failures []error
	openProject := sessioncmd.OpenProject(func(verb string) contracts.Name { return cli.TreeName(verb, &failures) }, living)
	if nameErr := errors.Join(failures...); nameErr != nil {
		return nameErr
	}
	leaves = append(leaves, openProject)
	if err := addCheckpointAndPRVerbs(reg, sessions, options, hostState, desk, leaves); err != nil {
		return err
	}
	if err := mountMemoryFamily(reg, sessions.messages, options.live.Get, hostState, sessions.memories); err != nil {
		return err
	}
	if err := mountScheduleFamily(reg, sessions.messages, options.live.Get, hostState, agents, schedSlot); err != nil {
		return err
	}
	if err := mountHosts(reg, sessions.messages, options, hosts); err != nil {
		return err
	}
	if err := mountApproveFamily(reg, sessions.messages, options.live.Get, hostState, approvals, asked, sessions, access, living.HookApprovals); err != nil {
		return err
	}
	if err := mountDevices(reg, sessions.messages, options, hostState); err != nil {
		return err
	}
	if err := mountProjects(reg, projectHost{messages: sessions.messages, lang: options.live.Get, store: hostState, writes: sessions.persists}); err != nil {
		return err
	}
	return mountOrganisations(reg, organisationHost{messages: sessions.messages, lang: options.live.Get, store: hostState, relay: &sessions.relay, ledger: options.ledger})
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
	return reg
}

func warnMCPPending(warn io.Writer, messages *clitext.Messages, lang languageSource, hostState *state.State) {
	for _, name := range hostState.MCPPendingSessions() {
		warnCatalog(warn, messages, lang, clitext.HostWarnMCPPending, clitext.Params{clitext.ParamSession: name})
	}
}

func wireSupervisor(sup *supervisor.Supervisor, layout RuntimeLayout, store *state.State, instID string, sessions *sessionTable) {
	sup.SetInstanceID(instID)
	sup.SetCommandSocket(func(session string) string { return daemonlink.SessionCommandPath(layout, instID, session) })
	sup.SetSessionToken(sessions.tokens.Issue)
	sup.SetHostLookup(func(name string) (supervisor.Placement, bool) {
		host, ok := store.FindHost(name)
		if !ok {
			return supervisor.Placement{}, false
		}
		return supervisor.Placement{SSH: host.SSH, Bin: host.Bin, HostKey: host.HostKey, KnownHosts: host.KnownHosts, BinSHA256: host.BinSHA256}, true
	})
	sup.SetGates(ungatedBackend)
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
	options.sessionSocket = daemonlink.NamedSocket()
	lang := options.operatorLanguage()
	hostState, err := loadOperatorState(options)
	if err != nil {
		return nil, LocalizeError(messages, lang, err)
	}
	if options.DefaultGateways == nil {
		options.DefaultGateways = kindsOf(gws)
	}
	var seed *home.Ref
	if options.Home != nil {
		seed = &home.Ref{ID: options.Home.ID, Type: options.Home.Type}
	}
	hostState.ApplyDefaults(seed, options.Workspace, options.Source)

	instID, err := operatorInstanceID(messages, options, hostState)
	unset, instanceUnset := errors.AsType[*instance.UnsetError](err)
	if err != nil && !instanceUnset {
		return nil, LocalizeError(messages, lang, err)
	}

	self, execErr := os.Executable()
	obs.LogCleanup(execErr)
	sup := supervisor.NewSupervisor(ctx, self, options.Runtime, options.sshVersion)
	sup.SetStatePath(options.StatePath)
	sup.SetBridgeEnv(append(startupsecret.Gateway.EnvPairs(), startupsecret.AnnounceKey.EnvPairs()...))
	sup.SetRemoteBridgeEnv(remoteBridgeEnvNames())
	cfg, err := loadHubConfig(messages, options.ConfigPath)
	if err != nil {
		return nil, err
	}
	options.workspaces = selfToolsWorkspaces(envx.Getenv, cfg)
	options.gatewayKinds = kindsOf(gws)
	options.pluginWrites = resolvePluginWrites(envx.Getenv, cfg).policy
	reg := newRegistry(messages)
	sessions := newSessionTable(messages, options.live.Get, hostState)
	approvals := newApprovals(messages, options.languageSource(), options.Warnings, hostState, sessions, reg.Index())
	_, err = buildRegistry(ctx, channelAdminsOf(gws, hostState.Home), options, hostState, sup, instID, nil, reg, approvals, sessions)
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
	if err := roleRefusals().Check(reg.Index()); err != nil {
		return nil, err
	}
	if instanceUnset {
		refuseSessionWritesWithoutInstance(reg, LocalizeError(messages, lang, unset))
	}
	forwardDaemonOwnedCommands(reg, options.Runtime, instID, forwarderFor(options.Runtime), options.OwnsState)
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

func watchNeeds(messages *clitext.Messages, store *state.State, journal *eventjournal.Journal) sessioncmd.WatchNeeds {
	return sessioncmd.WatchNeeds{Messages: messages, Recorded: func(name string) bool {
		_, recorded := store.FindSession(name)
		return recorded
	}, Events: journal}
}

func addCheckpointAndPRVerbs(reg *cli.Registry, sessions *sessionTable, options Options, hostState *state.State, desk *sessionforge.Desk, commands []contracts.Command) error {
	repo, err := sessionRepoCommands(sessions.messages, options.live.Get, hostState, filepath.Dir(options.StatePath), sessions, options.Models)
	if err != nil {
		return err
	}
	forge, err := forgecmd.SessionCommands(forgeNeeds(sessions.messages, options.languageSource(), hostState, desk, reg))
	if err != nil {
		return err
	}
	var unnamed []error
	attach := sessioncmd.Attach(sessionLeafNames(&unnamed), watchNeeds(sessions.messages, hostState, sessions.journal))
	if err := errors.Join(append(unnamed, reg.MountNative(attach))...); err != nil {
		return err
	}
	return mountSessionFamily(reg, slices.Concat(repo, forge, commands)...)
}

func addHostConnectorVerbs(sessions *sessionTable, reg *cli.Registry, options Options, hostState *state.State, partDir string, notices *noticeSlot, directory *connection.Directory, access *connection.Access) (hostedConnectors, error) {
	services := connectorServices(partDir, hostState, options.acceptedConnectors(pluginFamilies(reg), sessions.messages))
	carried := connectorWiring{messages: sessions.messages, lang: options.live.Get, store: hostState, notices: notices}.mount(reg, services)
	if err := mountConnectionFamily(reg, connectionFamily{messages: sessions.messages, lang: options.live.Get, store: hostState, directory: directory, relay: &sessions.relay, access: access, secrets: vaultcmd.StandardConsole(), tokens: storedTokens()}); err != nil {
		return hostedConnectors{}, err
	}
	return carried, nil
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
	obs.LogWriteFailure(fmt.Fprintln(warnsink.Writer(out), refused.Phrase(messages, i18n.Resolve(lang()))))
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

func (options Options) configuredLanguage() func() (string, error) {
	path := configPathOr(options.ConfigPath)
	return func() (string, error) {
		cfg, err := config.Load(path)
		if err != nil {
			return "", err
		}
		return language.Setting(cfg.Language), nil
	}
}

func (options Options) backendEnabled() func(vendor string) (bool, error) {
	path := configPathOr(options.ConfigPath)
	return func(vendor string) (bool, error) {
		cfg, err := config.Load(path)
		if err != nil {
			return false, err
		}
		return cfg.BackendEnabled(vendor), nil
	}
}
