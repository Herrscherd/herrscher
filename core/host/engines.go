package host

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/state/mcpview"
	"github.com/Herrscherd/herrscher/core/internal/ui/uicmd"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/provision"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/approval/consent"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/connection/launchenv"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpregistry"
	"github.com/Herrscherd/herrscher/core/internal/mcp/mcpweight"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/session/budget"
	"github.com/Herrscherd/herrscher/core/internal/session/home"
	"github.com/Herrscherd/herrscher/core/internal/session/homenotice"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/sessionmove/relocation"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/connectionview"
	"github.com/Herrscherd/herrscher/core/internal/state/hostview"
	"github.com/Herrscherd/herrscher/core/internal/state/provisionview"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionview"
	"github.com/Herrscherd/herrscher/core/internal/state/workplaceview"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
	"github.com/Herrscherd/herrscher/core/service"
	"github.com/Herrscherd/herrscher/core/statedir"
)

type registryAssembly struct {
	admins    channelAdmins
	options   Options
	store     *state.State
	instID    string
	registry  *cli.Registry
	approvals *approvaldesk.Desk
	sessions  *sessionTable
	line      operatorLine
	bridges   func(*provision.Desk) supervisor.Needs
}

type hostEngines struct {
	registryAssembly

	partDir    string
	daemon     service.Daemon
	supervisor *supervisor.Supervisor
	wt         *worktree.Worktreer
	inventory  *worktree.Inventory
	placer     hostview.Placer
	agents     *agent.Store
	voices     *agent.Directory
	folds      *transcripts.Cache
	asked      *consent.Broker
	lifecycle  sessioncmd.LifecycleNeeds
	announced  *homenotice.Teller
	folders    *provision.Desk
	homes      *home.Desk
	forge      *sessionforge.Desk
	infos      *sessionview.Infos
	connectors hostedConnectors
	directory  *connection.Directory
	access     *connection.Access
	fleet      *fleet.Desk
	moves      *relocation.Mover
	budget     *budget.Budget
	mcpServers *mcpregistry.Registry
	ui         uicmd.Needs
}

func newHostEngines(ctx context.Context, assembled registryAssembly) *hostEngines {
	assembled.options = withOperatorLanguage(assembled.options).withModels(assembled.sessions.messages)
	options, hostState, instID, sessions := assembled.options, assembled.store, assembled.instID, assembled.sessions
	messages, lang, log := sessions.messages, options.live.Get, operatorLogger(options.Warnings)
	partDir := filepath.Dir(options.StatePath)
	worktrees := worktree.NewWorktreer(messages, instID)
	serviceConfig, cfgErr := ServiceConfig(messages)
	obs.LogCleanup(cfgErr)
	agents := agent.NewStore(statedir.Agents(options.StatePath))
	applyUserBudget(agents)
	models := options.Models
	keeper := sessions.keeper
	folds := transcripts.NewCache(log)
	carried := connectorWiring{messages: messages, lang: lang, store: hostState, line: assembled.line}.mount(
		assembled.registry,
		connectionview.Services(partDir, hostState, options.acceptedConnectors(messages)),
	)
	directory := connectionSources{configPath: options.ConfigPath, partDir: partDir, families: carried.families.Names}.directory(messages, hostState)
	placer := newHostPlacer(messages, hostState, hostview.NewPlacement(hostState, hostDialer(messages, lang, options.Warnings, options.Runtime, options.sshVersion), func() string { return hostview.SourceVersion(ctx, hostState) }), instID, worktrees, options.workspaces)
	chooser := newLaunchChooser(launchAssembly{
		messages:       messages,
		store:          hostState,
		agents:         agents,
		models:         models,
		placer:         placer,
		connections:    connectionSources{configPath: options.ConfigPath, partDir: partDir}.directory(messages, hostState),
		backendEnabled: options.backendEnabled(),
		outage:         launchenv.NewOutage(options.keys, time.Now),
		fallback:       options.fallback,
		defaultCmd:     options.DefaultCmd,
		warnings:       options.Warnings,
	})
	homes := assembled.admins.desk(messages)
	asked := newConsent(messages, options.languageSource(), options.Warnings, hostState, agents, assembled.approvals)
	servers := mcpregistry.NewCatalog(hostState, keeper)
	folders := provision.New(provision.Needs{
		Agents:     agents,
		Sessions:   provisionview.Sessions{Store: hostState, Vendors: chooser, Gated: approval.Gates(ungatedBackend).Gated},
		Hosts:      placer,
		Source:     sessionMCPSource(servers),
		Recorded:   recordedMCPSource(servers),
		Workspaces: options.workspaces,
		Consent:    asked.AllowsTracked,
		Messages:   messages,
		Language:   lang,
		Log:        log,
	})
	places := newWorkplaces(workplaceAssembly{
		store:    hostState,
		hosts:    placer,
		forge:    forgeCloner{forges: carried.families, store: hostState},
		warnings: options.Warnings,
	})
	warnMCPPending(options.Warnings, messages, lang, hostState)
	sup := supervisor.New(ctx, wiredBridges(assembled.bridges(folders), options.Runtime, hostState, instID, sessions))
	infos := sessionview.NewInfos(sessionview.InfoNeeds{
		Store:      hostState,
		Tallies:    folds,
		Journals:   partDir,
		Branches:   worktrees,
		Compaction: sessions.compaction,
		Windows:    windowsOfSessions(models),
		Log:        hostState.Log(),
	})
	desk := newForgeDesk(sessions, options, hostState, agents)
	announced := newHomeNotices(sessions)
	hosts := newHostDesk(messages, options, hostState)
	return &hostEngines{
		registryAssembly: assembled,
		partDir:          partDir,
		daemon:           service.Installed{Config: serviceConfig, Source: hostState.SourceDir, Messages: messages, Language: options.languageSource()},
		supervisor:       sup,
		wt:               worktrees,
		inventory: worktree.NewInventory(worktree.InventoryNeeds{
			Workspaces: workplaceview.Workspaces{Store: hostState},
			Checkouts:  worktrees,
			Log:        log,
		}),
		placer: placer,
		agents: agents,
		voices: agent.NewDirectory(agents, os.Environ(), log, runningSessionOf(hostState, sessions)),
		folds:  folds,
		asked:  asked,
		lifecycle: newLifecycleNeeds(messages, lang, newLifecycleDesk(ctx, lifecycleAssembly{
			messages:   messages,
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
		})),
		announced:  announced,
		folders:    folders,
		homes:      homes,
		forge:      desk,
		infos:      infos,
		connectors: carried,
		directory:  directory,
		access:     newConnectionAccess(messages, hostState, directory, sessions, infos.LastActivity, time.Now),
		fleet:      hosts,
		moves:      newSessionMover(ctx, moveAssembly{messages: messages, lang: lang, store: hostState, sessions: sessions, supervisor: sup, placer: placer, accounts: hosts, partDir: partDir, approvals: assembled.approvals}),
		budget:     newSessionBudget(hostState, sessions, sessionstore.Spending{Store: hostState, Tallies: folds, Journals: partDir, Day: options.usage.DaySpend}, log),
		mcpServers: newMCPRegistry(
			mcpAgents{agents: agents},
			mcpSessions{Sessions: mcpview.Sessions{Store: hostState}, table: sessions, folders: folders},
			keeper,
			mcpweight.NewMeasurer(mcpweight.InheritOnly(mcpregistry.ProbeEnvironment()...)),
			func() bool { return options.workspaces.SelfToolsOff },
		),
		ui: newInterfaceNeeds(assembled.registry, options, hostState, partDir, carried.families.Names),
	}
}

func applyUserBudget(agents *agent.Store) {
	if n, ok := agent.UserBudgetFromEnv(os.Getenv); ok {
		agents.SetUserBudget(n)
	}
}

func warnMCPPending(warn io.Writer, messages *clitext.Messages, lang languageSource, hostState *state.State) {
	for _, name := range hostState.MCPPendingSessions() {
		warnCatalog(warn, messages, lang, clitext.HostWarnMCPPending, clitext.Params{clitext.ParamSession: name})
	}
}
