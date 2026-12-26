package manager

import (
	"context"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
)

// SkillProjectionRetireBound bounds the wait for the projection lock of a session whose skill projection is retired.
const SkillProjectionRetireBound = 5 * time.Second

// SetProjectionRetire wires the retirement of the skill projection of a session that is gone: it returns the copies it set aside, and it is given a bound on the time it may wait. nil skips the retirement.
func (h *Handler) SetProjectionRetire(fn func(ctx context.Context, session string) ([]string, error)) {
	h.retireProjection = fn
}

func (h *Handler) retireProjectionOf(ctx context.Context, session string) string {
	if h.retireProjection == nil {
		return ""
	}
	bounded, cancel := context.WithTimeout(context.WithoutCancel(ctx), h.projectionRetireBound)
	defer cancel()
	setAside, err := h.retireProjection(bounded, session)
	if err != nil {
		h.log.Warn("skill projection of a session not fully retired; the copies it could not set aside stay in place", "session", session, "set_aside", setAside, "err", err)
	}
	if len(setAside) == 0 {
		return ""
	}
	return "\n" + h.text(clitext.SessionProjectionSetAside, clitext.Params{clitext.ParamName: quoted(session), clitext.ParamCount: len(setAside)})
}
