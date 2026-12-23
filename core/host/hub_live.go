package host

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/usage"
)

func eventTap(publish func(string, contracts.Event), session string) func(contracts.Event) {
	if publish == nil {
		return nil
	}
	return func(e contracts.Event) { publish(session, e) }
}

func (h *hub) liveSink(ctx context.Context, sess state.Session) sessionSink {
	return sessionSink{
		Resume: func(tok string) {
			h.keepResumeTokenOf(sess, tok)
		},
		TurnOpened: func(turnID string) {
			h.openTurnMark(sess.Name, turnID)
		},
		TurnFinished: func(turnID, token string) {
			h.markTurnFinishedOf(sess, turnID, token)
		},
		TurnInterrupted: func(turnID string) {
			end := h.persists.begin()
			defer end()
			h.failUnfinishedReview(sess.Name)
		},
		TurnSettled: func(turnID string) {
			h.clearTurnMark(sess.Name, turnID)
		},
		Project: func(pinned string) {
			end := h.persists.begin()
			defer end()
			if err := h.st.SetProjectPinned(sess.Name, pinned); err != nil {
				warnLive(h.messages, h.warnings, h.sessionLanguageSource(sess.Name), msgWarnSessionProjectPin, map[string]any{nameParam: sess.Name, detailParam: err})
			}
		},
		Transcript: func(e state.TranscriptEntry) error {
			err := h.appendTranscript(sess.Name, e)
			if err != nil {
				warnLive(h.messages, h.warnings, h.sessionLanguageSource(sess.Name), msgWarnSessionTranscript, map[string]any{nameParam: sess.Name, detailParam: err})
			}
			return err
		},
		Checkpoint: func(turnID, text string) {
			h.takeCheckpoint(ctx, sess, turnID, text)
		},
		Usage: func(turnCtx context.Context, records []usage.Record) {
			h.recordUsage(turnCtx, sess, records)
		},
	}
}
