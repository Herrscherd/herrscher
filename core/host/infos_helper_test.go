package host

import (
	"github.com/Herrscherd/herrscher/core/internal/session/compaction"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionview"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func testInfos(st *state.State, partDir string) *sessionview.Infos {
	return sessionview.NewInfos(sessionview.InfoNeeds{
		Store:      st,
		Tallies:    transcripts.NewCache(discardLogger()),
		Journals:   partDir,
		Branches:   fakeBranches{},
		Compaction: &compaction.Policy{},
		Windows:    windowsOfSessions(nil),
		Log:        discardLogger(),
	})
}
