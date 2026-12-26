package host

import (
	"log/slog"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"

	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

const turnInterruptedKind = state.KindTurnInterrupted

func (h *hub) openTurnMark(session, turnID string) {
	if sess, ok := h.st.FindSession(session); ok && !h.announceInterruptedTurn(sess) {
		return
	}
	end := h.persists.Begin()
	defer end()
	if err := h.st.SetTaskDone(session, false); err != nil {
		slog.Warn("task done mark not cleared", "session", session, "err", err)
	}
	if err := h.st.SetInterruptedTurn(session, turnID); err != nil {
		warnLiveCaused(h.messages, h.warnings, h.sessionLanguageSource(session), err, clitext.WarnSessionTurnMarkSet, map[string]any{clitext.ParamName: session})
	}
}

func (h *hub) markTurnFinishedOf(origin state.Session, turnID, token string) {
	h.markTurnFinished(origin.Name, turnID, h.tokenStillCurrent(origin, token))
	h.failUnfinishedReview(origin)
}

func (h *hub) tokenStillCurrent(origin state.Session, token string) string {
	if !h.sameRunAsStored(origin) {
		return ""
	}
	return token
}

func (h *hub) sameRunAsStored(origin state.Session) bool {
	current, ok := h.st.FindSession(origin.Name)
	return ok && current.Account == origin.Account && current.Vendor == origin.Vendor && current.Cmd == origin.Cmd
}

func (h *hub) markTurnFinished(session, turnID, token string) {
	end := h.persists.Begin()
	defer end()
	if err := h.st.SetFinishedTurnAndResumeToken(session, turnID, token); err != nil {
		warnLiveCaused(h.messages, h.warnings, h.sessionLanguageSource(session), err, clitext.WarnSessionTurnMarkSet, map[string]any{clitext.ParamName: session})
	}
}

func (h *hub) failUnfinishedReview(reviewer state.Session) {
	end := h.persists.Begin()
	defer end()
	if _, err := h.st.FailAgentReviewBy(reviewer.Name, reviewer.Incarnation); err != nil {
		warnLiveCaused(h.messages, h.warnings, h.sessionLanguageSource(reviewer.Name), err, clitext.WarnSessionReviewFailed, map[string]any{clitext.ParamName: reviewer.Name})
	}
}

func (h *hub) clearTurnMark(session, turnID string) {
	end := h.persists.Begin()
	defer end()
	if err := h.st.ClearTurnMark(session, turnID); err != nil {
		warnLiveCaused(h.messages, h.warnings, h.sessionLanguageSource(session), err, clitext.WarnSessionTurnMarkClear, map[string]any{clitext.ParamName: session})
	}
}

func (h *hub) interruptionAnnounced(name, turnID string) bool {
	entries := transcripts.Last(h.st.Log(), state.TranscriptPath(h.partDir, name), scrollbackCap)
	for i := range entries {
		if entries[i].Kind == turnInterruptedKind && entries[i].TurnID == turnID {
			return true
		}
	}
	return false
}

func interruptedTurnEntry(turnID string) state.TranscriptEntry {
	return state.TranscriptEntry{
		Ts:     time.Now().UTC().Format(time.RFC3339Nano),
		Role:   "notice",
		Kind:   turnInterruptedKind,
		TurnID: turnID,
	}
}

func (h *hub) announceInterruptedTurn(sess state.Session) bool {
	if sess.InterruptedTurn == "" {
		return true
	}
	if sess.FinishedTurn == sess.InterruptedTurn || h.interruptionAnnounced(sess.Name, sess.InterruptedTurn) {
		h.clearTurnMark(sess.Name, sess.InterruptedTurn)
		return true
	}
	if err := h.appendTranscript(sess.Name, interruptedTurnEntry(sess.InterruptedTurn)); err != nil {
		lang := h.sessionLanguageSource(sess.Name)
		warnLiveCaused(h.messages, h.warnings, lang, err, clitext.WarnSessionTranscript, map[string]any{clitext.ParamName: sess.Name})
		return false
	}
	h.clearTurnMark(sess.Name, sess.InterruptedTurn)
	return true
}
