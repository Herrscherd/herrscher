package manager

import (
	"context"

	"github.com/Herrscherd/herrscher-contracts/protocol"

	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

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
