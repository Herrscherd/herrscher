package host

import "context"

func (h *hub) RestartWithResume(name, token string) error {
	sess, ok := h.st.FindSession(name)
	if !ok {
		return &NotFoundError{Kind: kindSession, Name: name}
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
		end := h.persists.begin()
		defer end()
		return h.st.SetResumeTokenAndClearInterruptedTurn(name, token)
	})
}
