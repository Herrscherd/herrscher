package manager

import (
	"time"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func (h *Handler) removeSession(sess state.Session) error {
	if sess.Parent == "" || sess.Parent == sess.Name {
		return h.st.RemoveSession(sess.Name)
	}
	return h.st.RemoveSessionRecordingClosedAgent(sess.Name, h.closedAgentOf(sess))
}

func (h *Handler) closedAgentOf(sess state.Session) state.ClosedAgent {
	tally := h.folds.Tally(state.TranscriptPath(h.partDir, sess.Name))
	status := tally.Status
	if status == "" {
		status = state.AgentOpen
	}
	return state.ClosedAgent{
		Name:    sess.Name,
		Status:  status,
		EndedAt: time.Now().UTC().Format(time.RFC3339),
		BusyMs:  tally.BusyMs,
		Cost:    tally.Assistant.Cost,
	}
}
