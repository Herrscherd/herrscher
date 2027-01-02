package sessionview

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/forge"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

// Rows returns every session as the state records it.
func (v *View) Rows() []protocol.SessionRow {
	sessions := v.needs.Store.SnapshotSessions()
	return v.rowsOf(sessions, state.SessionRoles{})
}

// DetailedRows returns every session with its role, its usage, its branch and what it is doing now, reading the branches and the
// transcripts for a bounded time.
func (v *View) DetailedRows(ctx context.Context) []protocol.SessionRow {
	sessions := v.needs.Store.SnapshotSessions()
	rows := v.rowsOf(sessions, v.needs.Store.ReadSessionRoles())
	mcpSets := v.needs.Store.MCPSetsOf()
	branchCtx, cancelBranches := context.WithTimeout(ctx, worktree.SessionsBranchBudget)
	defer cancelBranches()
	usageCtx, cancelUsage := context.WithTimeout(ctx, worktree.SessionsBranchBudget)
	defer cancelUsage()
	for idx := range rows {
		row, session := &rows[idx], sessions[idx]
		v.stampUsage(usageCtx, row)
		stampBudget(row, session)
		v.stampBranch(branchCtx, row, session)
		v.stampTurn(row)
		v.stampActivity(row)
		v.stampCoordination(row)
		v.stampMCP(row, mcpSets[row.Name])
	}
	return rows
}

// Row returns the session called name as the state records it.
func (v *View) Row(name string) (protocol.SessionRow, bool) {
	session, found := v.needs.Store.FindSession(name)
	if !found {
		return protocol.SessionRow{}, false
	}
	return v.rowOf(session, state.SessionRoles{}), true
}

// DetailedRow returns the session called name with its role, its usage and its running turn.
func (v *View) DetailedRow(ctx context.Context, name string) (protocol.SessionRow, bool) {
	session, found := v.needs.Store.FindSession(name)
	if !found {
		return protocol.SessionRow{}, false
	}
	row := v.rowOf(session, v.needs.Store.ReadSessionRoles())
	v.stampUsage(ctx, &row)
	v.stampTurn(&row)
	return row, true
}

func (v *View) rowsOf(sessions []state.Session, roles state.SessionRoles) []protocol.SessionRow {
	rows := make([]protocol.SessionRow, 0, len(sessions))
	for idx := range sessions {
		rows = append(rows, v.rowOf(sessions[idx], roles))
	}
	return rows
}

func (v *View) rowOf(session state.Session, roles state.SessionRoles) protocol.SessionRow {
	row := protocol.SessionRow{
		ID: session.Name, Incarnation: session.Incarnation, Name: session.Name, Agent: session.Agent, Project: session.Project,
		Repo: session.RepoName(), Status: statusOf(session), Worktree: session.Worktree, Gateways: session.BoundGateways(),
		Parent: session.Parent, Host: session.Host, Account: session.Account, Title: session.Title,
		Resumable: session.ResumeToken != "", TaskDone: session.TaskDone,
		OpenPullRequests:    roles.OpenPullRequests(session.Name),
		Follows:             followsOf(session),
		PreviousAgentsTotal: session.PreviousAgentsTotal,
		PreviousAgents:      previousAgentsOf(session.ClosedAgents),
	}
	if roles.Reviewing(session.Name, session.Incarnation) {
		row.Role = protocol.SessionPurposeReview
	}
	if session.PullRequest != 0 {
		row.PullRequest = pullRequestOf(session.PullRequestRecord())
	}
	if claim, claimed := v.needs.Store.IssueClaimOf(session.Name); claimed {
		row.Issue = issueOf(claim)
	}
	if level := approval.ToolAccessOf(session.Approvals); level != 0 {
		row.ToolAccess = level
	}
	return row
}

func statusOf(session state.Session) protocol.SessionStatus {
	switch {
	case session.Archived:
		return protocol.SessionArchived
	case session.PausedReason != 0:
		return protocol.SessionPaused
	}
	return protocol.SessionRunning
}

func followsOf(session state.Session) []protocol.SessionFollow {
	if len(session.Gateways) == 0 {
		return nil
	}
	follows := make([]protocol.SessionFollow, 0, len(session.Gateways))
	for _, gateway := range session.Gateways {
		follows = append(follows, protocol.SessionFollow{
			Gateway:         gateway,
			Place:           session.PinnedChannel(gateway),
			Level:           session.NotifyLevels[gateway],
			ThreadCreatedAt: session.GatewayOpenedAt[gateway],
		})
	}
	return follows
}

func previousAgentsOf(agents []state.ClosedAgent) []protocol.SessionPreviousAgent {
	if len(agents) == 0 {
		return nil
	}
	floor := max(len(agents)-state.ClosedAgentsLimit, 0)
	rows := make([]protocol.SessionPreviousAgent, 0, len(agents)-floor)
	for idx := len(agents) - 1; idx >= floor; idx-- {
		agent := agents[idx]
		rows = append(rows, protocol.SessionPreviousAgent{
			Name: agent.Name, Status: protocol.SessionAgentStatus(agent.Status), EndedAt: agent.EndedAt, DurationMs: agent.BusyMs, Cost: agent.Cost,
		})
	}
	return rows
}

func pullRequestOf(record forge.PullRequestRecord) *protocol.SessionPullRequest {
	row := &protocol.SessionPullRequest{
		Number: record.Number, State: pullRequestStateOf(record.State), Draft: record.Draft, URL: record.URL,
	}
	if record.Checks != contracts.ChecksUnknown {
		row.Checks = protocol.SessionChecks(record.Checks.String())
	}
	return row
}

func pullRequestStateOf(reported contracts.PullRequestState) protocol.SessionPullRequestState {
	switch reported {
	case contracts.PullRequestOpen:
		return protocol.SessionPullRequestOpen
	case contracts.PullRequestClosed:
		return protocol.SessionPullRequestClosed
	case contracts.PullRequestMerged:
		return protocol.SessionPullRequestMerged
	}
	return protocol.SessionPullRequestUnknown
}

func issueOf(claim forge.IssueClaim) *protocol.SessionIssue {
	if !claim.Read {
		return nil
	}
	return &protocol.SessionIssue{Number: claim.Number, Checked: &claim.Checked, Total: &claim.Total}
}
