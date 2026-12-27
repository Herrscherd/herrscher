// Package postureview reads, from the stored rules, servers, sessions and agents, what a session may do without asking.
package postureview

import (
	"errors"
	"io/fs"
	"path/filepath"

	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/approval/consent"
	"github.com/Herrscherd/herrscher/core/internal/mcp"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
)

const approvalsFile = "APPROVALS"

// Needs is everything a posture is read from. Agents may be nil, when no agent is known.
type Needs struct {
	Store  *state.State
	Rules  *approval.RuleBook
	Agents *agent.Store
	Report func(Trouble)
}

// Reader reads the posture of a session.
type Reader struct {
	needs Needs
}

// New returns a reader over what needs gives it.
func New(needs Needs) Reader {
	return Reader{needs: needs}
}

// Of returns the posture of a session. A session nobody stored still answers to the rules of the daemon.
func (r Reader) Of(session string) consent.Posture {
	mode, home := r.modeAndHome(session)
	standing := r.standing(session)
	standing = append(standing, r.toolRules()...)
	standing = append(standing, r.withoutSubagents()...)
	return consent.Posture{
		Policy: approval.Merge(standing, r.ofAgent(home)),
		Mode:   mode,
		Person: r.needs.Store.PersonOfSession(session),
		Wait:   r.needs.Store.ApprovalWait(),
	}
}

func (r Reader) standing(session string) approval.Policy {
	policy, unreadable := r.needs.Rules.Policy(session)
	for _, rule := range unreadable {
		kind := TroubleStoredRule
		if rule.Origin == approval.OriginLocked {
			kind = TroubleLockedRule
		}
		r.needs.Report(Trouble{Kind: kind, Rule: rule.Rule, Cause: rule.Cause})
	}
	return policy
}

func (r Reader) withoutSubagents() approval.Policy {
	if r.needs.Store.ExecutionDefaults().Subagents {
		return nil
	}
	return approval.WithoutSubagents()
}

func (r Reader) modeAndHome(session string) (approval.Mode, string) {
	sessions := r.needs.Store.SnapshotSessions()
	for index := range sessions {
		if entry := &sessions[index]; entry.Name == session {
			mode, _ := approval.ParseMode(entry.Approvals)
			return mode, r.homeOf(entry.Agent)
		}
	}
	return 0, ""
}

func (r Reader) homeOf(name string) string {
	if r.needs.Agents == nil || name == "" {
		return ""
	}
	found, ok := r.needs.Agents.Get(name)
	if !ok {
		return ""
	}
	return found.Home
}

func (r Reader) ofAgent(home string) approval.Policy {
	if home == "" {
		return nil
	}
	path := filepath.Join(home, approvalsFile)
	written, err := atomicfile.ReadIn(home, approvalsFile)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			r.needs.Report(Trouble{Kind: TroubleAgentFile, Path: path, Cause: err})
		}
		return nil
	}
	policy, unreadable := approval.ParsePolicy(string(written))
	for _, cause := range unreadable {
		r.needs.Report(Trouble{Kind: TroubleAgentRule, Path: path, Cause: cause})
	}
	return policy
}

func (r Reader) toolRules() approval.Policy {
	var policy approval.Policy
	servers := r.needs.Store.SnapshotMCPServers()
	for position := range servers {
		for tool, rule := range servers[position].ToolRules {
			if decision, ok := decisionOf(rule); ok {
				policy = append(policy, approval.Rule{Decision: decision, Tool: approval.MCPTool(servers[position].Name, tool)})
			}
		}
	}
	return policy
}

func decisionOf(rule mcp.ToolRule) (approval.Decision, bool) {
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
