package manager

import (
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/state"
	supervision "github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func (h *Handler) admitWorkdir(sess state.Session) error {
	if dir, gone := supervision.MissingDir(sess); gone {
		if err := h.persisted(func() error { return h.st.HoldPausedReason(sess.Name, state.PausedWorkdirGone) }); err != nil {
			return h.labelled("persist", clitext.HostErrPersist, err)
		}
		return sessionWorkdirGoneError(h.messages, h.currentLanguage(), sess.Name, dir)
	}
	if sess.PausedReason != state.PausedWorkdirGone {
		return nil
	}
	return h.persisted(func() error { return h.st.LiftPausedReason(sess.Name, state.PausedWorkdirGone) })
}
