package host

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/agentlaunch"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/health/healthcmd"
	"github.com/Herrscherd/herrscher/core/internal/access/accesscmd"
	"github.com/Herrscherd/herrscher/core/internal/access/whoamicmd"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/devices/devicescmd"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/noticefeed/noticecmd"
	"github.com/Herrscherd/herrscher/core/internal/session/board"
	"github.com/Herrscherd/herrscher/core/internal/session/queuecmd"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/forgecmd"
	"github.com/Herrscherd/herrscher/core/internal/settings"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/accessview"
	"github.com/Herrscherd/herrscher/core/internal/state/hostview"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionview"
	"github.com/Herrscherd/herrscher/core/internal/ui/uicmd"
	"github.com/Herrscherd/herrscher/core/internal/worktree/worktreecmd"
	"github.com/Herrscherd/herrscher/core/memorylink"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/modelcatalog/modelcmd"
	"github.com/Herrscherd/herrscher/core/operatorterminal"
	"github.com/Herrscherd/herrscher/core/plugincmd"
	"github.com/Herrscherd/herrscher/core/service/servicecmd"
	"github.com/Herrscherd/herrscher/core/terminalcmd"
	"github.com/Herrscherd/herrscher/core/usage/usagecmd"
	"github.com/Herrscherd/herrscher/core/vault"
	"github.com/Herrscherd/herrscher/core/vault/vaultcmd"
)

type commandTree struct {
	*hostEngines

	serving  serving
	messages *clitext.Messages
	lang     languageSource
}

func buildRegistry(ctx context.Context, assembled registryAssembly) error {
	return mountCommandTree(ctx, newHostEngines(ctx, assembled), serving{})
}

func mountCommandTree(ctx context.Context, engines *hostEngines, live serving) error {
	tree := commandTree{hostEngines: engines, serving: live, messages: engines.sessions.messages, lang: engines.options.live.Get}
	err := errors.Join(
		tree.mountSessions(),
		tree.mountWork(ctx),
		tree.mountReach(),
		tree.mountDaemon(),
		tree.mountGateways(),
		accesscmd.Mount(tree.registry, roleNeeds(tree.registry, tree.messages, tree.options, tree.store)),
	)
	if err != nil {
		return err
	}
	for _, refusal := range plugincmd.Mount(tree.registry, plugincmd.Needs{Gateways: tree.options.GatewayCommands, Plugins: plugin.Default.Plugins(), Lend: memorylink.Lend(tree.sessions.memories), ConnectorFamilies: tree.connectors.families.Names()}) {
		warnHostError(tree.options.Warnings, tree.messages, tree.options.languageSource(), refusal)
	}
	localizeCommandErrors(tree.messages, tree.registry, tree.store, tree.options.live)
	return nil
}

func (t commandTree) mountSessions() error {
	settled, settingsErr := sessionSettingsCommands(t.sessions, t.lang, t.store, t.lifecycle, newAccountDesk(t.messages, t.store, t.sessions, t.placer, t.serving.bridges), t.budget)
	lived, lifecycleErr := sessionLifecycleCommands(t.lifecycle, t.messages, t.lang, t.store, t.asked, t.sessions, t.moves)
	repo, repoErr := sessionRepoCommands(t.messages, t.lang, t.store, newRewindDesk(t.store, t.sessions, t.options.Models, t.serving.launcher), newBackstage(t.store, t.partDir, t.serving.admitRead))
	forge, forgeErr := forgecmd.SessionCommands(t.forgeNeeds())
	own, ownErr := namedSessionLeaves(t.sessionLeaves)
	queue, queueErr := queuecmd.Family(queueNeeds(t.messages, t.lang, t.store, t.sessions, t.serving.mentions))
	announcements, noticeErr := noticecmd.Family(noticecmd.Needs{
		Feed:     t.sessions.notices,
		People:   accessview.Of(t.store),
		Routes:   t.store,
		Surfaces: func() []string { return kindsOf(t.sessions.gateways) },
		Messages: t.messages,
	})
	var unnamed []error
	attach := sessioncmd.Attach(sessionLeafNames(&unnamed), t.watchNeeds())
	err := errors.Join(append(unnamed, settingsErr, lifecycleErr, repoErr, forgeErr, ownErr, queueErr, noticeErr)...)
	if err != nil {
		return err
	}
	return errors.Join(
		t.registry.MountNative(queue, announcements, attach),
		mountSessionFamily(t.registry, slices.Concat(repo, forge, settled, own, lived)...),
	)
}

func (t commandTree) mountGateways() error {
	plugins := settings.NewPlugins(plugin.Default.Plugins, settings.NewVariables(settings.Places{File: daemonEnvFile, Vault: vault.DefaultDir}))
	return mountGatewayFamily(t.registry, gatewayFamily{store: t.store, sessions: t.sessions, boot: t.options.DefaultGateways, plugins: plugins, chatWait: chatReadWait, access: t.options.deviceAccess, missing: t.options.InstallableGateways})
}

func (t commandTree) sessionLeaves(name func(string) command.Name) []command.Command {
	oneShots := t.oneShots()
	recorded := sessionview.New(sessionview.Needs{
		Store:        t.store,
		Tallies:      t.folds,
		Journals:     t.partDir,
		Branches:     t.wt,
		Turns:        t.sessions,
		Waits:        t.sessions,
		Coordination: t.serving.coordination,
		Channel:      func(session state.Session) string { return t.homes.Shown(session.Conversation()) },
		Log:          operatorLogger(t.options.Warnings),
	})
	looks := board.NewSeen(time.Now)
	sessionBoard := sessionview.NewBoard(sessionview.BoardNeeds{
		Store:    t.store,
		Tallies:  t.folds,
		Journals: t.partDir,
		Branches: t.wt,
		Working:  t.sessions.Working,
		Waiting:  waitingSessions(t.approvals),
		SeenAt:   looks.Since,
	})
	followers := newFollowers(t.store, t.sessions, t.homes, t.lang, operatorLogger(t.options.Warnings))
	return slices.Concat(
		[]command.Command{
			sessioncmd.Seed(name, oneShots.needs()),
			sessionSendLeaf(name, t.sessions),
			sessionPickLeaf(name, t.messages, t.lang, t.access, t.approvals, t.sessions),
			sessioncmd.Context(name("context"), steerNeeds(t.messages, t.lang, t.store, t.sessions)),
			sessioncmd.Watch(name, t.watchNeeds()),
			sessioncmd.OpenProject(name, t.lifecycle),
			sessionHandoffCmd(name, handoverAssembly{
				lang:         t.lang,
				reg:          t.registry,
				store:        t.store,
				sessions:     t.sessions,
				ask:          oneShots.brief,
				checkAccount: t.lifecycle.CheckPayment,
			}),
		},
		coordinationCommands(name, t.lang, t.store, t.sessions, t.options.Warnings, t.serving.commandedCoordinator),
		sessioncmd.Reads(name, sessioncmd.ReadNeeds{Messages: t.messages, Language: t.lang, Roster: recorded, Conversations: recorded}),
		sessioncmd.Follows(name, sessioncmd.FollowNeeds{Messages: t.messages, Language: t.lang, Followers: followers}),
		sessioncmd.BoardCommands(name, sessioncmd.BoardNeeds{Language: t.lang, Infos: t.infos, Board: sessionBoard, Looks: looks}),
	)
}

func (t commandTree) oneShots() oneShotDesk {
	return oneShotDesk{
		sessions: t.sessions,
		store:    t.store,
		layout:   t.options.Runtime,
		instID:   t.instID,
		forward:  t.serving.seedForwarder(t.options.Runtime),
		served:   t.serving.seeds,
		models:   t.options.Models,
		ledger:   localUsageLedger(t.partDir, t.store, t.messages, t.options.Warnings, operatorLogger(t.options.Warnings)),
	}
}

func (t commandTree) watchNeeds() sessioncmd.WatchNeeds {
	return sessioncmd.WatchNeeds{Messages: t.messages, Recorded: recordedIn(t.store), Events: t.sessions.journal}
}

func (t commandTree) forgeNeeds() forgecmd.Needs {
	return forgeNeeds(t.messages, t.options.languageSource(), t.store, t.forge, t.serving.delegateReview, t.registry)
}

func (t commandTree) mountWork(ctx context.Context) error {
	projects := projectHost{messages: t.messages, lang: t.lang, store: t.store, writes: t.sessions.persists}
	worktrees, worktreeErr := worktreecmd.Family(t.inventory, hostview.Remotes{Placer: t.placer}, worktreeRules{projects: newProjects(projects)}, t.messages, t.options.languageSource())
	forge, forgeErr := forgecmd.Family(t.forgeNeeds())
	skills, skillErr := skillFamily(t.messages, t.lang, t.store, t.sessions.memories)
	err := errors.Join(worktreeErr, forgeErr, skillErr)
	if err != nil {
		return err
	}
	return errors.Join(
		t.registry.MountNative(worktrees, forge, skills),
		mountAgents(ctx, t.registry, agentHost{messages: t.messages, lang: t.options.languageSource(), warnings: t.options.Warnings, store: t.store, agents: t.agents, voices: t.voices, running: runningSessionOf(t.store, t.sessions), models: t.options.Models, gateways: t.options.gatewayKinds, deps: t.sessions.gateways, memory: t.sessions.memories, partDir: t.partDir, configPath: t.options.ConfigPath, families: t.connectors.families.Names, approvals: t.approvals, day: t.options.usage.DaySpend, mcpServers: agentMCPServers(mcpregistry.NewCatalog(t.store, t.sessions.keeper))}),
		mountMemoryFamily(t.registry, t.messages, t.lang, t.store, t.sessions.memories),
		mountScheduleFamily(t.registry, t.messages, t.lang, t.store, t.agents, t.serving.fireSchedule),
		mountProjects(t.registry, projects),
		mountOrganisations(t.registry, organisationHost{messages: t.messages, lang: t.lang, store: t.store, relay: t.sessions.relay, ledger: t.options.ledger}),
	)
}

func (t commandTree) mountReach() error {
	return errors.Join(
		mountMCPFamily(t.registry, t.messages, t.lang, t.mcpServers, t.folders, mcpUsage{store: t.store, agents: t.agents, log: operatorLogger(t.options.Warnings)}),
		mountHosts(t.registry, t.messages, t.options, t.fleet),
		mountDevices(t.registry, t.messages, t.options, t.store),
		mountConnectionFamily(t.registry, connectionFamily{messages: t.messages, lang: t.lang, store: t.store, directory: t.directory, relay: t.sessions.relay, access: t.access, secrets: vaultcmd.StandardConsole(), tokens: connection.StoredTokens()}),
		mountApproveFamily(t.registry, t.messages, t.lang, t.store, t.approvals, t.asked, t.sessions, t.access, t.lifecycle.HookApprovals),
		uicmd.Mount(t.registry, t.ui),
	)
}

func (t commandTree) mountDaemon() error {
	services, serviceErr := servicecmd.Family(servicecmd.Needs{Messages: t.messages, Language: t.options.languageSource(), Daemon: t.daemon})
	vaults, vaultErr := vaultcmd.Family(vaultcmd.Needs{Messages: t.messages, Language: t.lang, Console: vaultcmd.StandardConsole()})
	whoami, whoamiErr := whoamicmd.Command(whoamicmd.Needs{Messages: t.messages, Language: t.options.operatorLanguage, Whois: accessview.Of(t.store).Whois})
	commands, commandsErr := commandsNode(t.messages, t.lang, t.registry)
	health, healthErr := healthcmd.Leaf(t.serving.checkHealth)
	spent, usageErr := usagecmd.Leaf(t.options.usage.Report)
	models, modelsErr := modelcmd.Family(modelcmd.Needs{
		Messages: t.messages,
		Lang:     t.lang,
		DiscoveryAt: func(statePath string) *modelcatalog.Discovery {
			return agentlaunch.ModelDiscoveryAt(t.messages, statePath)
		},
		RefreshLimit:   modelsRefreshLimit,
		BackendEnabled: t.options.backendEnabled(),
	})
	routes, routesErr := devicescmd.Routes(t.options.deviceAccess.Routes)
	err := errors.Join(serviceErr, vaultErr, whoamiErr, commandsErr, healthErr, usageErr, modelsErr, routesErr)
	if err != nil {
		return err
	}
	return errors.Join(
		t.registry.MountNative(services, vaults, whoami, commands, health, spent, models, routes),
		terminalcmd.Mount(t.registry, operatorterminal.DaemonRuns(operatorterminal.AccountNeeds(t.messages, t.lang, t.options.usage))),
		mountSettings(t.registry, t.messages, t.lang, daemonSettings(t.options.ConfigPath), t.line, newDaemonChoices(t.admins.home, t.options, t.store, t.sessions.persists)),
	)
}
