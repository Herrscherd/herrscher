package host

import (
	"context"
	"log/slog"

	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func bindSkillProjectionRetire(ctx context.Context, store *state.State, statePath string, log *slog.Logger) {
	base := skillProjectionBase(statePath)
	dirs := declaration.SkillsDirs()
	store.OnSessionRemoved(func(session string) {
		_, err := skilllibrary.RetireProjection(context.WithoutCancel(ctx), skilllibrary.Projection{Base: base, Session: session, Dirs: dirs})
		if err != nil {
			log.Warn("skill projection of a removed session not fully retired; the copies it could not set aside stay in place", "session", session, "err", err)
		}
	})
	retired, err := skilllibrary.RetireAbandoned(ctx, base, dirs, store.SessionNamed)
	for _, session := range retired {
		log.Info("skill projection of a session gone while the daemon was stopped retired", "session", session)
	}
	if err != nil {
		log.Warn("skill projection left over from a stopped daemon not fully retired", "err", err)
	}
}
