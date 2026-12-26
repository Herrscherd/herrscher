package host

import (
	"fmt"
	"log/slog"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/session/pause"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/localized"
)

var errSessionWorkdirGone = localized.NewSentinel(clitext.HostFaultSessionWorkdirGone, "its folder no longer exists, so it cannot be resumed. Close it with force:true to remove it, or restore the folder first")

func (h *hub) admitWorkdir(sess state.Session) error {
	if dir, gone := supervisor.MissingDir(sessionstore.Supervised(sess)); gone {
		h.holdWorkdirGone(sess.Name)
		return h.localized(fmt.Errorf("%s: %w (%s)", sess.Name, errSessionWorkdirGone, dir))
	}
	if sess.PausedReason == pause.WorkdirGone {
		return h.st.LiftPausedReason(sess.Name, pause.WorkdirGone)
	}
	return nil
}

func (h *hub) holdWorkdirGone(name string) {
	if err := h.st.HoldPausedReason(name, pause.WorkdirGone); err != nil {
		slog.Warn("pause of a session whose folder is gone was not saved", "session", name, "err", err)
	}
}
