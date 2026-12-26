package sessionstore

import (
	"cmp"

	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

// Supervised tells what the bridge of a recorded session runs from: its memory roots come before its placement.
func Supervised(recorded state.Session) supervisor.Session {
	return supervisor.Session{
		Name:             recorded.Name,
		Incarnation:      recorded.Incarnation,
		ChannelID:        recorded.ChannelID,
		Host:             recorded.Host,
		Dir:              recorded.RunDir(),
		Worktree:         recorded.Worktree,
		Command:          recorded.Cmd,
		Project:          cmp.Or(recorded.MemoryProject, recorded.Project),
		ProjectPinned:    recorded.ProjectPinned,
		Agent:            cmp.Or(recorded.MemoryAgent, recorded.Agent),
		Backend:          recorded.Backend,
		Vendor:           recorded.Vendor,
		Account:          recorded.Account,
		Model:            recorded.ModelID,
		Extractor:        recorded.Extractor,
		Journal:          recorded.Journal,
		ConsolidateEvery: recorded.ConsolidateEvery,
		ResumeToken:      recorded.ResumeToken,
		Approvals:        recorded.Approvals,
	}
}
