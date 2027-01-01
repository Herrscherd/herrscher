package host

import (
	"context"
	"io"
	"maps"
	"os"
	"slices"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	contractsmemory "github.com/Herrscherd/herrscher-contracts/memory"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/agentcmd"
	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/memory"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/singleturn"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/accessview"
	"github.com/Herrscherd/herrscher/core/memorylink"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/vault"
)

const (
	memoryCountWait = 2 * time.Second
	botStandingWait = 5 * time.Second
	maskDots        = "••••••"
)

type agentHost struct {
	messages   *clitext.Messages
	lang       languageSource
	warnings   io.Writer
	store      *state.State
	agents     *agent.Store
	voices     *agent.Directory
	running    agent.RunningSession
	models     *modelcatalog.Discovery
	gateways   []string
	deps       []Deps
	memory     memorylink.Source
	partDir    string
	configPath string
	families   func() []string
	approvals  *approvaldesk.Desk
	day        func(countSubscriptions bool) (float64, error)
	mcpServers func(ctx context.Context, name string) agent.MCPSource
}

func mountAgents(ctx context.Context, reg *cli.Registry, host agentHost) error {
	return agentcmd.Mount(reg, agentcmd.Needs{
		Messages:       host.messages,
		Language:       host.lang,
		Memories:       host.memoriesOf,
		BotPending:     host.botPending,
		BotDesk:        func(kind string) (gateway.BotDesk, bool) { return botDeskOf(host.deps, kind) },
		BotCredential:  host.botCredential,
		BotWait:        botStandingWait,
		BotMappings:    func() (map[string]authz.Role, error) { return accessview.Of(host.store).Mappings() },
		BotApprovers:   func() ([]authz.Approver, error) { return accessview.Of(host.store).Approvers() },
		RunningSession: host.running,
		Plugin:         reg.Dispatch,
		Soul: soulDrafter{
			turns:   singleturn.New(singleturn.Needs{Backends: plugin.Default.Backends, Getenv: os.Getenv}),
			store:   host.store,
			partDir: host.partDir,
			day:     host.day,
			log:     operatorLogger(host.warnings),
		},
		Agents: agent.NewRoster(agent.RosterNeeds{
			Store:               host.agents,
			Voices:              host.voices,
			Tokens:              vaultTokens{},
			LiveBots:            host,
			Names:               host.store,
			Connectors:          connectors.AgentRenamer{PartDir: host.partDir, Families: host.families},
			IssueAgents:         issueTriggerAgents(host.messages, host.configPath),
			Gateways:            func() []string { return host.gateways },
			KnowsHost:           host.knowsHost,
			FallbackVendor:      func(modelID string) (string, error) { return host.fallbackVendor(ctx, modelID) },
			SessionsOf:          host.sessionsOf,
			SoulSessionsOf:      host.soulSessionsOf,
			PullRequestAgentsOf: host.pullRequestAgentsOf,
			MCPServers:          host.mcpServers,
			OrgKnown:            host.orgKnown,
			Log:                 operatorLogger(host.warnings),
		}),
	})
}

func issueTriggerAgents(messages *clitext.Messages, configPath string) func() (map[string]string, error) {
	return func() (map[string]string, error) {
		cfg, err := loadHubConfig(messages, configPath)
		if err != nil {
			return nil, err
		}
		agents := make(map[string]string, len(cfg.IssueTriggers))
		for repo, trigger := range cfg.IssueTriggers {
			agents[repo] = trigger.Agent
		}
		return agents, nil
	}
}

func (h agentHost) orgKnown(org string) bool {
	_, known := h.store.FindOrg(org)
	return known
}

func (h agentHost) knowsHost(name string) bool {
	if name == fleet.Local {
		return true
	}
	_, known := h.store.FindHost(name)
	return known
}

func (h agentHost) fallbackVendor(ctx context.Context, modelID string) (string, error) {
	vendor, err := h.models.VendorOf(ctx, plugin.Default.Backends(), modelID)
	if err != nil {
		return "", err
	}
	return vendor, h.models.CheckChoice(ctx, plugin.Default.Backends(), vendor, modelID)
}

func (h agentHost) pullRequestAgentsOf() []string {
	names := make(map[string]bool)
	sessions := h.store.SnapshotSessions()
	for index := range sessions {
		if sessions[index].PullRequest > 0 && sessions[index].Agent != "" {
			names[sessions[index].Agent] = true
		}
	}
	return slices.Collect(maps.Keys(names))
}

func (h agentHost) sessionsOf(agentName string) []string {
	var names []string
	sessions := h.store.SnapshotSessions()
	for index := range sessions {
		if sessions[index].Agent == agentName {
			names = append(names, sessions[index].Name)
		}
	}
	return names
}

func (h agentHost) botPending(name, kind string) int {
	return botPending(h.store, h.approvals, name, kind)
}

func (h agentHost) botCredential(ctx context.Context, name, kind string) (agentcmd.BotCredential, bool) {
	token := h.voices.TokenOf(kind, name)
	if !token.Valid() {
		return agentcmd.BotCredential{}, false
	}
	held := agentcmd.BotCredential{Masked: maskedToken(token.Secret(), maskDots)}
	held.Vault = h.vaultHolds(ctx, agent.BotTokenKey(kind, name), token.Secret())
	return held, true
}

func (h agentHost) vaultHolds(ctx context.Context, key, secret string) bool {
	stored, err := vault.EnvVars(ctx, vault.DefaultDir())
	if err != nil {
		operatorLogger(h.warnings).Warn("vault not read for a bot token", "key", key, "err", err)
		return false
	}
	return stored[key] == secret
}

func (h agentHost) memoriesOf(ctx context.Context, name string) (int, bool) {
	if err := sessionMemoryGate(h.store, projects.RoleRead)(ctx); err != nil {
		return 0, false
	}
	bounded, cancel := context.WithTimeout(ctx, memoryCountWait)
	defer cancel()
	count := 0
	_, err := memorylink.Lend(h.memory)(bounded, func(held contractsmemory.Memory) (contracts.Result, error) {
		counted, err := memory.CountOfAgent(bounded, held, name)
		count = counted
		return contracts.Result{}, err
	})
	if err != nil {
		operatorLogger(h.warnings).Warn("memories of the agent not counted", "agent", name, "err", err)
		return 0, false
	}
	return count, true
}

func (h agentHost) soulSessionsOf(ctx context.Context, agentName, fingerprint string) []agent.SoulSession {
	var stale []agent.SoulSession
	sessions := h.store.SnapshotSessions()
	for index := range sessions {
		session := &sessions[index]
		if session.Agent != agentName || session.Archived || session.SoulFingerprint == "" || session.SoulFingerprint == fingerprint {
			continue
		}
		if !accessview.Of(h.store).Listed(ctx, session.Name) {
			continue
		}
		stale = append(stale, agent.SoulSession{Name: session.Name, Title: sessionTitleOrName(session)})
	}
	return stale
}

func sessionTitleOrName(session *state.Session) string {
	if session.Title != "" {
		return session.Title
	}
	return session.Name
}

func memberOf(store *state.State) agent.InOrganisation {
	return func(org, person string) bool {
		_, member := store.OrgRoleOf(org, person)
		return member
	}
}
