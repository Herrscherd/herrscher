package host

import (
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

const (
	overviewWaiting  = "waiting"
	overviewWorking  = "working"
	overviewArchived = "archived"
	overviewIdle     = "idle"
	overviewReview   = "review"
	overviewTextMax  = 240
)

// SessionOverview is one row of the sessions board: a session's state, what it
// has cost, and the last thing it said.
type SessionOverview struct {
	Name       string   `json:"name"`
	Vendor     string   `json:"vendor"`
	Gateways   []string `json:"gateways"`
	State      string   `json:"state"`
	Cost       float64  `json:"cost"`
	LastTs     string   `json:"last_ts"`
	LastDoneTs string   `json:"last_done_ts"`
	LastText   string   `json:"last_text"`
}

func classifySession(waiting, working, archived, review bool) string {
	switch {
	case waiting:
		return overviewWaiting
	case working:
		return overviewWorking
	case archived:
		return overviewArchived
	case review:
		return overviewReview
	default:
		return overviewIdle
	}
}

func clipOverviewText(text string) string {
	runes := []rune(text)
	if len(runes) > overviewTextMax {
		return string(runes[:overviewTextMax])
	}
	return text
}

type overviewSource struct {
	st        *state.State
	partDir   string
	sessions  *sessionTable
	approvals *approvalTable
	folds     *transcripts.Cache
	seen      *seenTable
}

func (src overviewSource) overviews() []SessionOverview {
	waiting := make(map[string]bool)
	for _, pending := range pendingApprovals(src.approvals) {
		waiting[pending.Session] = true
	}
	sessions := src.st.SnapshotSessions()
	out := make([]SessionOverview, 0, len(sessions))
	for index := range sessions {
		live := &sessions[index]
		tally := src.folds.Tally(state.TranscriptPath(src.partDir, live.Name))
		driver := src.sessions.lookup(live.Name)
		working := driver != nil && driver.inTurn()
		out = append(out, SessionOverview{
			Name:       live.Name,
			Vendor:     live.Vendor,
			Gateways:   live.BoundGateways(),
			State:      classifySession(waiting[live.Name], working, live.Archived, needsReview(tally.LastDone, src.seen.since(live.Name))),
			Cost:       tally.Cost,
			LastTs:     tally.LastTs,
			LastDoneTs: tally.LastDone,
			LastText:   clipOverviewText(tally.LastText),
		})
	}
	return out
}
