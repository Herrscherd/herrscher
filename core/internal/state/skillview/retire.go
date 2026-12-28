package skillview

import (
	"context"
	"log/slog"

	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/session/lifecycle"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

// ProjectionRetirer returns what sets aside the projection of a session the state file at statePath no longer has.
func ProjectionRetirer(statePath string) func(ctx context.Context, session string) ([]string, error) {
	base := ProjectionBase(statePath)
	dirs := declaration.SkillsDirs()
	return func(ctx context.Context, session string) ([]string, error) {
		report, err := skilllibrary.RetireProjection(ctx, skilllibrary.Projection{Base: base, Session: session, Dirs: dirs, Live: sessionLive(statePath, session)})
		return report.SetAside, err
	}
}

// RetireOrphans sets aside the projections of the sessions gone while the daemon was stopped, and logs each outcome.
func RetireOrphans(ctx context.Context, store *state.State, statePath string, log *slog.Logger) {
	outcomes, err := skilllibrary.RetireAbandoned(ctx, ProjectionBase(statePath), declaration.SkillsDirs(), store.SessionNamed, lifecycle.ProjectionRetireBound)
	for _, outcome := range outcomes {
		if outcome.Err != nil {
			log.Warn("skill projection of a session gone while the daemon was stopped not fully retired; the copies it could not set aside stay in place", "session", outcome.Session, "set_aside", outcome.Report.SetAside, "err", outcome.Err)
			continue
		}
		log.Info("skill projection of a session gone while the daemon was stopped retired", "session", outcome.Session, "set_aside", outcome.Report.SetAside)
	}
	if err != nil {
		log.Warn("skill projection left over from a stopped daemon not listed", "err", err)
	}
}
