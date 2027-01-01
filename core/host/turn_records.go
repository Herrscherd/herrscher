package host

import (
	"context"
	"log/slog"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/session/trail"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/usage"
)

func eventTap(publish func(string, contracts.Event), session string) func(contracts.Event) {
	if publish == nil {
		return nil
	}
	return func(e contracts.Event) { publish(session, e) }
}

type turnRecords struct {
	hostVoice

	store       *state.State
	sessions    *sessionTable
	partDir     string
	log         *slog.Logger
	trail       *trail.Trail
	checkpoints checkpointTaker
	turnPushes  *sessiongit.TurnPushes
	turnReviews *sessionforge.TurnReviews
}

func newTurnRecords(voice hostVoice, needs hubNeeds) *turnRecords {
	records := &turnRecords{
		hostVoice:   voice,
		store:       needs.store,
		sessions:    needs.sessions,
		partDir:     needs.partDir,
		log:         needs.log,
		checkpoints: newRewindDesk(needs.store, needs.sessions, needs.models, nil),
		turnPushes:  needs.turnPushes,
		turnReviews: needs.turnReviews,
	}
	records.trail = records.openTrail()
	return records
}

func (r *turnRecords) openTrail() *trail.Trail {
	return trail.New(trail.Needs{
		Store:  sessionstore.Trails{State: r.store},
		Folder: r.partDir,
		Writes: r.sessions.persists,
		Warn: func(session string, cause error, key clitext.Key, params clitext.Params) {
			warnLiveCaused(r.messages, r.warnings, r.languages.session(session), cause, key, params)
		},
		Now: time.Now,
		Log: r.store.Log(),
	})
}

func (r *turnRecords) liveSink(sess state.Session) sessionSink {
	return sessionSink{
		Marks:      liveMarks{records: r, session: sess},
		Transcript: func(entry transcripts.Entry) error { return r.trail.Record(sess.Name, entry) },
		Usage: func(turnCtx context.Context, records []usage.Record) {
			r.recordUsage(turnCtx, sess, records)
		},
		Participant: func(personID string) { r.trail.Joined(sess.Name, personID) },
		Project:     func(pinned string) { r.trail.Pin(sess.Name, pinned) },
	}
}

type liveMarks struct {
	records *turnRecords
	session state.Session
}

func (m liveMarks) Opened(ctx context.Context, turnID, text string) {
	m.records.sessions.turnWaits.Clear(m.session.Name)
	m.records.trail.Open(m.session.Name, turnID)
	m.records.takeCheckpoint(ctx, m.session, turnID, text)
}

func (m liveMarks) Finished(turnID, token string) {
	m.records.sessions.turnWaits.Clear(m.session.Name)
	m.records.trail.Finish(sessionstore.RunOf(m.session), turnID, token)
	m.records.turnPushes.AtTurnEnd(m.session.Name)
}

func (m liveMarks) Completed(turnID string, fromSession bool) {
	m.records.turnReviews.AtTurnEnd(m.session.Name, fromSession)
}

func (m liveMarks) Failed(string) {
	m.records.sessions.turnWaits.Fail(m.session.Name, time.Now())
}

func (m liveMarks) Interrupted(_, token string) {
	m.records.trail.Interrupt(sessionstore.RunOf(m.session), token)
}

func (m liveMarks) Settled(turnID string) {
	m.records.trail.Settle(m.session.Name, turnID)
}
