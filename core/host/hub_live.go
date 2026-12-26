package host

import (
	"context"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/internal/session/participants"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
	"github.com/Herrscherd/herrscher/core/usage"
)

func eventTap(publish func(string, contracts.Event), session string) func(contracts.Event) {
	if publish == nil {
		return nil
	}
	return func(e contracts.Event) { publish(session, e) }
}

func (h *hub) liveSink(sess state.Session) sessionSink {
	return sessionSink{
		Marks: liveMarks{hub: h, session: sess},
		Transcript: func(e transcripts.Entry) error {
			err := h.appendTranscript(sess.Name, e)
			if err != nil {
				warnLiveCaused(h.messages, h.warnings, h.sessionLanguageSource(sess.Name), err, clitext.WarnSessionTranscript, map[string]any{clitext.ParamName: sess.Name})
			}
			return err
		},
		Usage: func(turnCtx context.Context, records []usage.Record) {
			h.recordUsage(turnCtx, sess, records)
		},
		Participant: func(personID string) {
			end := h.persists.Begin()
			defer end()
			_, err := participants.Append(h.log, participants.Path(h.partDir, sess.Name), personID)
			obs.LogCleanup(err)
		},
		Project: func(pinned string) {
			end := h.persists.Begin()
			defer end()
			if err := h.st.SetProjectPinned(sess.Name, pinned); err != nil {
				warnLiveCaused(h.messages, h.warnings, h.sessionLanguageSource(sess.Name), err, clitext.WarnSessionProjectPin, map[string]any{clitext.ParamName: sess.Name})
			}
		},
	}
}

type liveMarks struct {
	hub     *hub
	session state.Session
}

func (m liveMarks) Opened(ctx context.Context, turnID, text string) {
	m.hub.sessions.turnWaits.clear(m.session.Name)
	m.hub.openTurnMark(m.session.Name, turnID)
	m.hub.takeCheckpoint(ctx, m.session, turnID, text)
}

func (m liveMarks) Finished(turnID, token string) {
	m.hub.sessions.turnWaits.clear(m.session.Name)
	m.hub.markTurnFinishedOf(m.session, turnID, token)
	m.hub.turnPushes.AtTurnEnd(m.session.Name)
}

func (m liveMarks) Failed(string) {
	m.hub.sessions.turnWaits.fail(m.session.Name, time.Now())
}

func (m liveMarks) Interrupted(_, token string) {
	if token != "" {
		m.hub.keepResumeTokenOf(m.session, token)
	}
	m.hub.failUnfinishedReview(m.session)
}

func (m liveMarks) Settled(turnID string) {
	m.hub.clearTurnMark(m.session.Name, turnID)
}
