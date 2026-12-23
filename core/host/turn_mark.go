package host

import (
	"time"

	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

const turnInterruptedKind = state.KindTurnInterrupted

func (h *hub) openTurnMark(session, turnID string) {
	if sess, ok := h.st.FindSession(session); ok && !h.announceInterruptedTurn(sess) {
		return
	}
	end := h.persists.begin()
	defer end()
	if err := h.st.SetInterruptedTurn(session, turnID); err != nil {
		warnLive(h.messages, h.warnings, h.sessionLanguageSource(session), msgWarnSessionTurnMarkSet, map[string]any{nameParam: session, detailParam: err})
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
	end := h.persists.begin()
	defer end()
	if err := h.st.SetFinishedTurnAndResumeToken(session, turnID, token); err != nil {
		warnLive(h.messages, h.warnings, h.sessionLanguageSource(session), msgWarnSessionTurnMarkSet, map[string]any{nameParam: session, detailParam: err})
	}
}

func (h *hub) failUnfinishedReview(reviewer state.Session) {
	end := h.persists.begin()
	defer end()
	if _, err := h.st.FailAgentReviewBy(reviewer.Name, reviewer.Incarnation); err != nil {
		warnLive(h.messages, h.warnings, h.sessionLanguageSource(reviewer.Name), msgWarnSessionReviewFailed, map[string]any{nameParam: reviewer.Name, detailParam: err})
	}
}

func (h *hub) clearTurnMark(session, turnID string) {
	end := h.persists.begin()
	defer end()
	if err := h.st.ClearTurnMark(session, turnID); err != nil {
		warnLive(h.messages, h.warnings, h.sessionLanguageSource(session), msgWarnSessionTurnMarkClear, map[string]any{nameParam: session, detailParam: err})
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
		warnLive(h.messages, h.warnings, lang, msgWarnSessionTranscript, map[string]any{nameParam: sess.Name, detailParam: err})
		return false
	}
	h.clearTurnMark(sess.Name, sess.InterruptedTurn)
	return true
}
