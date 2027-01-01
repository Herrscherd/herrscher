package oneshot

import (
	"context"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/session/signinwait"
)

// Marks records what a one-shot turn changes of its session.
type Marks struct {
	Session string
	Begun   func()
	Resume  func(token string)
	Waits   *signinwait.Failures
}

// Opened records that the session works again.
func (m Marks) Opened(context.Context, string, string) {
	m.Waits.Clear(m.Session)
	if m.Begun != nil {
		m.Begun()
	}
}

// Finished keeps the resume token of a turn that ended well.
func (m Marks) Finished(_, token string) {
	m.Waits.Clear(m.Session)
	m.keep(token)
}

// Failed records that the session may wait for a sign in.
func (m Marks) Failed(string) {
	m.Waits.Fail(m.Session, time.Now())
}

// Interrupted keeps the resume token of a turn that was stopped.
func (m Marks) Interrupted(_, token string) {
	m.keep(token)
}

// Completed records nothing: a one-shot turn starts no review.
func (Marks) Completed(string, bool) {}

// Settled records nothing: a one-shot turn leaves no mark behind.
func (Marks) Settled(string) {}

func (m Marks) keep(token string) {
	if token != "" && m.Resume != nil {
		m.Resume(token)
	}
}
