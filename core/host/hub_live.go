package host

import (
	"context"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/session/trail"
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

func (h *hub) openTrail() *trail.Trail {
	return trail.New(trail.Needs{
		Store:  sessionstore.Trails{State: h.st},
		Folder: h.partDir,
		Writes: h.sessions.persists,
		Warn: func(session string, cause error, key clitext.Key, params clitext.Params) {
			warnLiveCaused(h.messages, h.warnings, h.sessionLanguageSource(session), cause, key, params)
		},
		Now: time.Now,
		Log: h.st.Log(),
	})
}

func (h *hub) liveSink(sess state.Session) sessionSink {
	return sessionSink{
		Marks:      liveMarks{hub: h, session: sess},
		Transcript: func(entry transcripts.Entry) error { return h.trail.Record(sess.Name, entry) },
		Usage: func(turnCtx context.Context, records []usage.Record) {
			h.recordUsage(turnCtx, sess, records)
		},
		Participant: func(personID string) { h.trail.Joined(sess.Name, personID) },
		Project:     func(pinned string) { h.trail.Pin(sess.Name, pinned) },
	}
}

type liveMarks struct {
	hub     *hub
	session state.Session
}

func (m liveMarks) Opened(ctx context.Context, turnID, text string) {
	m.hub.sessions.turnWaits.Clear(m.session.Name)
	m.hub.trail.Open(m.session.Name, turnID)
	m.hub.takeCheckpoint(ctx, m.session, turnID, text)
}

func (m liveMarks) Finished(turnID, token string) {
	m.hub.sessions.turnWaits.Clear(m.session.Name)
	m.hub.trail.Finish(sessionstore.RunOf(m.session), turnID, token)
	m.hub.turnPushes.AtTurnEnd(m.session.Name)
}

func (m liveMarks) Failed(string) {
	m.hub.sessions.turnWaits.Fail(m.session.Name, time.Now())
}

func (m liveMarks) Interrupted(_, token string) {
	m.hub.trail.Interrupt(sessionstore.RunOf(m.session), token)
}

func (m liveMarks) Settled(turnID string) {
	m.hub.trail.Settle(m.session.Name, turnID)
}
