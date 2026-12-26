package host

import (
	"github.com/Herrscherd/herrscher/core/internal/sessiongit"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type sessionCheckouts struct {
	store *state.State
}

func (c sessionCheckouts) Session(name string) (sessiongit.Session, bool) {
	sess, ok := c.store.FindSession(name)
	if !ok {
		return sessiongit.Session{}, false
	}
	checkout := gitCheckoutOf(sess)
	checkout.Rules = c.store.SessionWorktreeRules(name)
	return checkout, true
}

func gitCheckoutOf(sess state.Session) sessiongit.Session {
	return sessiongit.Session{Name: sess.Name, Remote: sess.Host != "", Dir: sessionDir(sess), Base: sess.Base}
}
