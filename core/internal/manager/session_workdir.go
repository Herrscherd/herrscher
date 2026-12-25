package manager

import (
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/state"
	supervision "github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func (h *Handler) admitWorkdir(sess state.Session) error {
	if _, gone := supervision.MissingDir(sess); gone {
		if err := h.persisted(func() error { return h.st.HoldPausedReason(sess.Name, pause.WorkdirGone) }); err != nil {
			return h.causedBy(clitext.HostErrPersist, clitext.Params{}, err)
		}
		return sessionWorkdirGoneError(h.messages, h.currentLanguage(), sess.Name)
	}
	if sess.PausedReason != pause.WorkdirGone {
		return nil
	}
	return h.persisted(func() error { return h.st.LiftPausedReason(sess.Name, pause.WorkdirGone) })
}
