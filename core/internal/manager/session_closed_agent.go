package manager

import (
	"time"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func (h *Handler) recordClosedAgent(sess state.Session) {
	if sess.Parent == "" || sess.Parent == sess.Name {
		return
	}
	tally := h.folds.Tally(state.TranscriptPath(h.partDir, sess.Name))
	status := tally.Status
	if status == "" {
		status = state.AgentOpen
	}
	agent := state.ClosedAgent{
		Name:    sess.Name,
		Status:  status,
		EndedAt: time.Now().UTC().Format(time.RFC3339),
		BusyMs:  tally.BusyMs,
		Cost:    tally.Assistant.Cost,
	}
	h.warnIfFailed(h.persisted(func() error { return h.st.RecordClosedAgent(sess.Parent, agent) }), "record closed agent of "+sess.Parent)
}
