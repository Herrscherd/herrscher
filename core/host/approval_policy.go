package host

import (
	"errors"
	"io"
	"io/fs"
	"path/filepath"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/config"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

const approvalsFile = "APPROVALS"

func ruleBookOf(store *state.State) *approval.RuleBook {
	return approval.NewRuleBook(store, configuredLockedRules)
}

func configuredLockedRules() []string {
	cfg, err := config.Load(config.DefaultPath())
	if err != nil {
		return nil
	}
	return cfg.LockedRules()
}

func standingPolicy(messages *clitext.Messages, lang languageSource, warn io.Writer, store *state.State, session string) approval.Policy {
	policy, unreadable := ruleBookOf(store).Policy(session)
	for _, rule := range unreadable {
		warnLiveCaused(messages, warn, lang, rule.Cause, unreadableRuleWarning(rule.Origin), map[string]any{clitext.ParamRule: rule.Rule})
	}
	return policy
}

func unreadableRuleWarning(origin approval.Origin) clitext.Key {
	if origin == approval.OriginLocked {
		return clitext.WarnApprovalsLockedRule
	}
	return clitext.WarnApprovalsStateRule
}

func readAgentPolicy(messages *clitext.Messages, lang languageSource, warn io.Writer, home string) approval.Policy {
	if home == "" {
		return nil
	}
	path := filepath.Join(home, approvalsFile)
	buf, err := atomicfile.ReadIn(home, approvalsFile)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			warnLiveCaused(messages, warn, lang, err, clitext.WarnApprovalsUnreadable, map[string]any{clitext.ParamVaultPath: path})
		}
		return nil
	}
	pol, errs := approval.ParsePolicy(string(buf))
	for _, e := range errs {
		warnLiveCaused(messages, warn, lang, e, clitext.WarnApprovalsFile, map[string]any{clitext.ParamVaultPath: path})
	}
	return pol
}

func sessionPolicy(messages *clitext.Messages, lang languageSource, warn io.Writer, hostState *state.State, agents *agent.Store, session string) (approval.Policy, approval.Mode) {
	daemon := standingPolicy(messages, lang, warn, hostState, session)
	daemon = append(daemon, mcpToolPolicy(hostState)...)
	daemon = append(daemon, subagentPolicy(hostState)...)
	mode, home := sessionModeAndHome(hostState, agents, session)
	return approval.Merge(daemon, readAgentPolicy(messages, lang, warn, home)), mode
}

func subagentPolicy(hostState *state.State) approval.Policy {
	if hostState.ExecutionDefaults().Subagents {
		return nil
	}
	return approval.WithoutSubagents()
}

func sessionModeAndHome(hostState *state.State, agents *agent.Store, session string) (approval.Mode, string) {
	var mode approval.Mode
	var home string
	sessions := hostState.SnapshotSessions()
	for idx := range sessions {
		entry := sessions[idx]
		if entry.Name == session {
			mode, _ = approval.ParseMode(entry.Approvals)
			home = homeOfAgent(agents, entry.Agent)
			break
		}
	}
	return mode, home
}

func homeOfAgent(agents *agent.Store, name string) string {
	if agents == nil || name == "" {
		return ""
	}
	found, ok := agents.Get(name)
	if !ok {
		return ""
	}
	return found.Home
}

func mcpToolPolicy(hostState *state.State) approval.Policy {
	var policy approval.Policy
	servers := hostState.SnapshotMCPServers()
	for position := range servers {
		for tool, rule := range servers[position].ToolRules {
			if decision, ok := mcpToolDecision(rule); ok {
				policy = append(policy, approval.Rule{Decision: decision, Tool: approval.MCPTool(servers[position].Name, tool)})
			}
		}
	}
	return policy
}

func mcpToolDecision(rule mcp.ToolRule) (approval.Decision, bool) {
	switch rule {
	case mcp.ToolAuto:
		return approval.Allow, true
	case mcp.ToolAsk:
		return approval.Ask, true
	case mcp.ToolNever:
		return approval.Deny, true
	}
	return 0, false
}
