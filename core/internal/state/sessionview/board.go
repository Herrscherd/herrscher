package sessionview

import (
	"context"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/board"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

// BoardNeeds is what a Board reads. Waiting names the sessions that wait for the answer of a person.
type BoardNeeds struct {
	Store    *state.State
	Tallies  *transcripts.Cache
	Journals string
	Branches worktree.BranchReader
	Working  func(name string) bool
	Waiting  func() map[string]bool
	SeenAt   func(name string) time.Time
}

// Board reads where each recorded session stands.
type Board struct {
	needs BoardNeeds
}

// NewBoard returns a Board over needs.
func NewBoard(needs BoardNeeds) *Board {
	return &Board{needs: needs}
}

// Rows returns every session, reading the branches and the transcripts for a bounded time.
func (b *Board) Rows(ctx context.Context) []board.Row {
	budgeted, cancel := context.WithTimeout(ctx, worktree.SessionsBranchBudget)
	defer cancel()
	waiting := b.needs.Waiting()
	sessions := b.needs.Store.SnapshotSessions()
	rows := make([]board.Row, 0, len(sessions))
	for idx := range sessions {
		rows = append(rows, b.row(budgeted, sessions[idx], waiting[sessions[idx].Name]))
	}
	return rows
}

func (b *Board) row(ctx context.Context, session state.Session, waiting bool) board.Row {
	row := board.Row{
		Name:     session.Name,
		Title:    session.Title,
		Vendor:   session.Vendor,
		Host:     session.Host,
		Account:  session.Account,
		Gateways: session.BoundGateways(),
	}
	tally, complete := b.needs.Tallies.TallyWithin(ctx, transcripts.Path(b.needs.Journals, session.Name))
	if complete {
		row.Cost, row.LastTs, row.LastDoneTs, row.LastText = &tally.Cost, tally.LastTs, tally.LastDone, tally.LastText
	}
	row.Incomplete = !complete
	row.Branch = localBranch(ctx, b.needs.Branches, session)
	row.State = board.StateOf(board.Facts{
		Waiting:  waiting,
		Working:  b.needs.Working(session.Name),
		Archived: session.Archived,
		Complete: complete,
		LastDone: row.LastDoneTs,
		SeenAt:   b.needs.SeenAt(session.Name),
	})
	return row
}
