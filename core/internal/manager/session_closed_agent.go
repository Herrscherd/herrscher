package manager

import (
	"strconv"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/state"
)

func (h *Handler) removeSession(sess state.Session) error {
	if sess.Parent == "" || sess.Parent == sess.Name {
		released, err := h.st.RemoveSession(sess.Name)
		if err != nil {
			return err
		}
		h.removeReleasedArchives(released)
		return nil
	}
	agent := h.closedAgentOf(sess)
	archive := closedTranscriptName(sess.Name)
	agent.Transcript = archive
	live := state.TranscriptPath(h.partDir, sess.Name)
	if err := state.MoveSessionFile(live, state.TranscriptPath(h.partDir, archive)); err != nil {
		return err
	}
	h.folds.Forget(live)
	released, err := h.st.RemoveSessionRecordingClosedAgent(sess.Name, agent)
	if err != nil {
		h.restoreClosedTranscript(archive, sess.Name)
		return err
	}
	h.removeReleasedArchives(released)
	return nil
}

func (h *Handler) removeReleasedArchives(released []string) {
	for _, archive := range released {
		h.warnIfFailed(state.RemoveTranscript(state.TranscriptPath(h.partDir, archive)), "remove archived transcript "+archive)
	}
}

func (h *Handler) restoreClosedTranscript(archive, name string) {
	if err := state.MoveSessionFile(state.TranscriptPath(h.partDir, archive), state.TranscriptPath(h.partDir, name)); err != nil {
		h.log.Warn("restore the transcript of a session whose removal failed", "session", name, "err", err)
	}
}

func closedTranscriptName(name string) string {
	return name + ".closed-" + strconv.FormatInt(time.Now().UnixNano(), 10)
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
		Person:  h.st.PersonOfSession(sess.Name),
	}
}
