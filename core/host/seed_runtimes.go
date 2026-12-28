package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval/consent"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/modelcatalog"
	"github.com/Herrscherd/herrscher/core/usage"
)

type seedRuntimes struct {
	hostVoice

	records  *turnRecords
	backend  func(context.Context, state.Session) (contracts.Backend, error)
	models   *modelcatalog.Discovery
	asked    *consent.Broker
	sessions *sessionTable
}

func (s *seedRuntimes) runtime() oneShotSeedRuntime {
	oneShot := s.sessions.oneShotPersists()
	left := s.records.trail.Under(oneShot)
	return oneShotSeedRuntime{
		warnings:        s.warnings,
		messages:        s.messages,
		sessionLanguage: s.languages.session,
		publish:         s.sessions.notices.Publish,
		backend:         s.backend,
		models:          s.models,
		sessions:        s.sessions,
		turnWaits:       s.sessions.turnWaits,
		asked:           s.asked,
		persists:        oneShot,
		memories:        s.sessions.memories,
		recordUsage: func(ctx context.Context, sess state.Session, records []usage.Record) {
			s.records.recordUsageWith(ctx, oneShot, sess, records)
		},
		resume:        left.KeepToken,
		clearTaskDone: left.ReopenTask,
		record: func(session string, entry transcripts.Entry) error {
			err := left.Write(session, entry)
			if err != nil {
				warnLiveCaused(s.messages, s.warnings, s.languages.session(session), err, clitext.WarnSessionSeedTranscript, map[string]any{clitext.ParamName: session})
			}
			return err
		},
	}
}
