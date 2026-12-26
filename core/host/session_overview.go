package host

import (
	"context"

	"github.com/Herrscherd/herrscher/core/internal/approval/approvaldesk"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

const (
	overviewWaiting  = "waiting"
	overviewWorking  = "working"
	overviewArchived = "archived"
	overviewIdle     = "idle"
	overviewReview   = "review"
	overviewUnknown  = "unknown"
)

// SessionOverview is one row of the sessions board: a session's state, what it
// has cost, and the last thing it said. Incomplete marks a row whose transcript
// could not be read within its budget, so its cost and last activity are absent.
type SessionOverview struct {
	Name       string   `json:"name"`
	Title      string   `json:"title,omitempty"`
	Vendor     string   `json:"vendor"`
	Host       string   `json:"host"`
	Branch     string   `json:"branch"`
	Account    string   `json:"account"`
	Gateways   []string `json:"gateways"`
	State      string   `json:"state"`
	Cost       *float64 `json:"cost,omitempty"`
	LastTs     string   `json:"last_ts,omitempty"`
	LastDoneTs string   `json:"last_done_ts,omitempty"`
	LastText   string   `json:"last_text,omitempty"`
	Incomplete bool     `json:"incomplete,omitempty"`
}

func classifySession(waiting, working, archived, complete, review bool) string {
	switch {
	case waiting:
		return overviewWaiting
	case working:
		return overviewWorking
	case archived:
		return overviewArchived
	case !complete:
		return overviewUnknown
	case review:
		return overviewReview
	default:
		return overviewIdle
	}
}

type overviewSource struct {
	st        *state.State
	branches  worktree.BranchReader
	partDir   string
	sessions  *sessionTable
	approvals *approvaldesk.Desk
	folds     *transcripts.Cache
	seen      *seenTable
}

func transcriptTally(ctx context.Context, folds *transcripts.Cache, path string) (transcripts.Tally, bool) {
	tally, complete := folds.TallyWithin(ctx, path)
	if !complete {
		return transcripts.Tally{}, false
	}
	return tally, true
}

func knownCost(cost float64, complete bool) *float64 {
	if !complete {
		return nil
	}
	return &cost
}

func (src overviewSource) overviews(ctx context.Context) []SessionOverview {
	waiting := make(map[string]bool)
	pending := src.approvals.Waiting()
	for index := range pending {
		waiting[pending[index].Session] = true
	}
	sessions := src.st.SnapshotSessions()
	out := make([]SessionOverview, 0, len(sessions))
	for index := range sessions {
		live := &sessions[index]
		tally, complete := transcriptTally(ctx, src.folds, state.TranscriptPath(src.partDir, live.Name))
		driver := src.sessions.Lookup(live.Name)
		working := driver != nil && driver.Engine.Working()
		out = append(out, SessionOverview{
			Name:       live.Name,
			Title:      live.Title,
			Vendor:     live.Vendor,
			Host:       live.Host,
			Branch:     localBranch(ctx, src.branches, *live),
			Account:    live.Account,
			Gateways:   live.BoundGateways(),
			State:      classifySession(waiting[live.Name], working, live.Archived, complete, needsReview(tally.LastDone, src.seen.since(live.Name))),
			Cost:       knownCost(tally.Cost, complete),
			LastTs:     tally.LastTs,
			LastDoneTs: tally.LastDone,
			LastText:   tally.LastText,
			Incomplete: !complete,
		})
	}
	return out
}
