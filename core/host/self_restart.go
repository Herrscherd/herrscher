package host

import (
	"log/slog"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/selfrestart"
)

func newSelfRestartResumption(running *hub, store selfrestart.Store, log *slog.Logger) *selfrestart.Resumption {
	sessions := running.sessions
	return selfrestart.New(selfrestart.Needs{
		Store: store,
		Seed:  sessions.attemptSeeder(),
		Text: func(session string) string {
			return sessions.messages.For(running.sessionLanguageSource(session)()).Text(clitext.DaemonRestartResumed, nil)
		},
		Postpone: sessions.PostponeResume,
		Now:      time.Now,
		After:    time.After,
		Log:      log,
	})
}
