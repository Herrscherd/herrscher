package host

import (
	"context"

	"github.com/Herrscherd/herrscher/core/clitext"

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
		TurnInterrupted: func(string) {
			h.failUnfinishedReview(sess)
		},
		TurnSettled: func(turnID string) {
			h.clearTurnMark(sess.Name, turnID)
		},
		Project: func(pinned string) {
			end := h.persists.Begin()
			defer end()
			if err := h.st.SetProjectPinned(sess.Name, pinned); err != nil {
				warnLiveCaused(h.messages, h.warnings, h.sessionLanguageSource(sess.Name), err, clitext.WarnSessionProjectPin, map[string]any{clitext.ParamName: sess.Name})
			}
		},
		Transcript: func(e state.TranscriptEntry) error {
			err := h.appendTranscript(sess.Name, e)
			if err != nil {
				warnLiveCaused(h.messages, h.warnings, h.sessionLanguageSource(sess.Name), err, clitext.WarnSessionTranscript, map[string]any{clitext.ParamName: sess.Name})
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
