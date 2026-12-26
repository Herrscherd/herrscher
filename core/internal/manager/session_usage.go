package manager

import (
	"context"

	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/usage"
)

func cohortTotals(target state.Session, all []state.Session,
	usageFor func(state.Session) sessionUsage, countSubscriptions bool,
) sessionUsage {
	byName := make(map[string]state.Session, len(all))
	children := make(map[string][]string, len(all))
	for i := range all {
		session := all[i]
		byName[session.Name] = session
		if session.Parent != "" && session.Parent != session.Name {
			children[session.Parent] = append(children[session.Parent], session.Name)
		}
	}
	var charges []usage.Charge
	visited := make(map[string]bool)
	var walk func(name string)
	walk = func(name string) {
		if visited[name] {
			return
		}
		visited[name] = true
		member, ok := byName[name]
		if !ok {
			return
		}
		spent := usageFor(member)
		charges = append(charges, usage.Charge{Cost: spent.cost, Tokens: spent.tokens, Subscription: spent.subscription})
		for _, ch := range children[name] {
			walk(ch)
		}
	}
	walk(state.TreeRoot(all, target.Name))
	counted := usage.CountedSpend(charges, countSubscriptions)
	return sessionUsage{cost: counted.Cost, tokens: counted.Tokens}
}

func usageView(tally transcripts.Tally) *protocol.SessionUsage {
	if tally.Entries == 0 {
		return nil
	}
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

func (h *Handler) attachUsage(ctx context.Context, row *protocol.SessionRow) {
	tally, complete := h.folds.TallyWithin(ctx, state.TranscriptPath(h.partDir, row.Name))
	row.LaunchedAt = tally.StartedAt
	if !complete {
		row.UsageIncomplete = true
		return
	}
	if view := usageView(tally); view != nil {
		row.Usage = view
		if tally.LastUser != "" {
			row.Task = tally.LastUser
		}
		if tally.FirstUser != "" {
			row.Brief = tally.FirstUser
		}
	}
}

func (h *Handler) usageOf(session state.Session) sessionUsage {
	spent := h.folds.Tally(state.TranscriptPath(h.partDir, session.Name)).Assistant
	return sessionUsage{cost: spent.Cost, tokens: nonNegativeCount(spent.TokensIn + spent.TokensOut), subscription: h.st.ConnectionSubscription(session.Connection)}
}
