package host

import (
	"context"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/roster"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
)

func (h *hub) RestartBridge(name string) error {
	sess, ok := h.st.FindSession(name)
	if !ok {
		return &roster.NotFoundError{Name: name}
	}
	if !h.isLive(name) || h.restartBridge == nil {
		return nil
	}
	if err := h.refuseClosingSession(sess); err != nil {
		return err
	}
	return h.restartBridge(sess, h.teardownGrace)
}

func (h *hub) RestartWithResume(name, token string) error {
	sess, ok := h.st.FindSession(name)
	if !ok {
		return &roster.NotFoundError{Name: name}
	}
	if err := h.refuseClosingSession(sess); err != nil {
		return err
	}
	if err := h.admitWorkdir(sess); err != nil {
		return err
	}
	h.goDead(name)
	sess.ResumeToken = token
	sess.InterruptedTurn = ""
	return h.goLiveStarted(context.Background(), sess, func() error {
		end := h.sessions.persists.Begin()
		defer end()
		return h.st.SetResumeTokenAndClearInterruptedTurn(name, token)
	})
}

func supervisedBridge(run func(supervisor.Session, time.Duration) error) func(state.Session, time.Duration) error {
	return func(sess state.Session, grace time.Duration) error {
		return run(sessionstore.Supervised(sess), grace)
	}
}
