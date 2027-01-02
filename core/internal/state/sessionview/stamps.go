package sessionview

import (
	"context"
	"slices"

	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

func (v *View) stampUsage(ctx context.Context, row *protocol.SessionRow) {
	tally, complete := v.needs.Tallies.TallyWithin(ctx, transcripts.Path(v.needs.Journals, row.Name))
	row.LaunchedAt = tally.StartedAt
	if !complete {
		row.UsageIncomplete = true
		return
	}
	if tally.Entries == 0 {
		return
	}
	row.Usage = usageOf(tally)
	row.Task = tally.LastUser
	row.Brief = tally.FirstUser
}

func usageOf(tally transcripts.Tally) *protocol.SessionUsage {
	spent := tally.Assistant
	return &protocol.SessionUsage{
		StartedAt:   tally.StartedAt,
		Turns:       spent.Turns,
		Cost:        spent.Cost,
		TokensIn:    spent.TokensIn,
		TokensOut:   spent.TokensOut,
		CacheRead:   spent.CacheRead,
		CacheCreate: spent.CacheCreate,
		ToolCalls:   spent.ToolCalls,
		Messages:    tally.Messages,
		LastTurnMs:  tally.LastTurnMs,
		LastReply:   tally.LastReply,
		LastReplyAt: tally.LastReplyAt,
	}
}

func stampBudget(row *protocol.SessionRow, session state.Session) {
	if session.CostCap == 0 && session.TokenCap == 0 && session.CohortCostCap == 0 &&
		session.CohortTokenCap == 0 && session.PausedReason == 0 {
		return
	}
	if row.Usage == nil {
		row.Usage = &protocol.SessionUsage{}
	}
	row.Usage.CostCap = session.CostCap
	row.Usage.TokenCap = session.TokenCap
	row.Usage.CohortCostCap = session.CohortCostCap
	row.Usage.CohortTokenCap = session.CohortTokenCap
	row.Usage.PausedReason = protocol.SessionPauseReason(session.PausedReason.String())
}

func (v *View) stampBranch(ctx context.Context, row *protocol.SessionRow, session state.Session) {
	row.Branch = localBranch(ctx, v.needs.Branches, session)
}

func localBranch(ctx context.Context, branches worktree.BranchReader, session state.Session) string {
	if session.Host != "" {
		return ""
	}
	return worktree.CheckedOutBranch(ctx, branches, session.Worktree)
}

func (v *View) stampTurn(row *protocol.SessionRow) {
	if at, running := v.needs.Turns.TurnStartedAt(row.Name); running {
		row.TurnStartedAt = &at
	}
}

func (v *View) stampActivity(row *protocol.SessionRow) {
	if text, shown := v.needs.Turns.ActivityOf(row.Name); shown {
		row.Activity = text
	}
}

func (v *View) stampCoordination(row *protocol.SessionRow) {
	view, coordinated := v.needs.Coordination(row.Name)
	if !coordinated {
		return
	}
	row.Coordination = &protocol.SessionCoordination{
		Role: protocol.SessionRole(view.Role), Lead: view.Lead, Reported: view.Reported,
		Expected: view.Expected, Complete: view.Complete,
	}
}

func (v *View) stampMCP(row *protocol.SessionRow, sets state.SessionMCPSets) {
	mcp := &protocol.SessionMCP{
		Servers: slices.Sorted(slices.Values(sets.Served)),
		Off:     slices.Sorted(slices.Values(sets.Cut)),
	}
	if v.needs.Waits != nil {
		if server, waiting := v.needs.Waits.WaitingFor(row.Name); waiting {
			mcp.Wanted = &protocol.SessionMCPWanted{Server: server}
		}
	}
	row.MCP = mcp
}
