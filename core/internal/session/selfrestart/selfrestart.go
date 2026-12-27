// Package selfrestart resumes the sessions that restarted the daemon from inside their own turn, once it is up again.
package selfrestart

import (
	"context"
	"log/slog"
	"slices"
	"time"
)

const (
	resumeWait  = 2 * time.Minute
	resumeRetry = 2 * time.Second
)

// Store remembers which sessions restarted the daemon.
type Store interface {
	TakeRestartResumes() ([]string, error)
	KeepRestartResumes(sessions []string) error
}

// Needs is everything a Resumption is built from. Every field is required. Seed gives a session a task and says whether it took it, Text words the task in the language of the session, and Postpone tells a session that it is resumed at the next start only.
type Needs struct {
	Store    Store
	Seed     func(session, task string) bool
	Text     func(session string) string
	Postpone func(session string)
	Now      func() time.Time
	After    func(wait time.Duration) <-chan time.Time
	Log      *slog.Logger
}

// Resumption gives their turn back to the sessions that restarted the daemon.
type Resumption struct {
	needs Needs
}

// New returns the resumption built from needs.
func New(needs Needs) *Resumption {
	return &Resumption{needs: needs}
}

// Run seeds every session that waits for its turn, again and again until each took it, ctx ends or two minutes went by. The sessions left are kept for the next start and told so.
func (r *Resumption) Run(ctx context.Context) {
	pending, err := r.needs.Store.TakeRestartResumes()
	if err != nil {
		r.needs.Log.Warn("self restart: the sessions to resume were not read, they remain pending until the next start", "err", err)
	}
	if unresumed := r.resume(ctx, pending); len(unresumed) > 0 {
		r.postpone(unresumed)
	}
}

func (r *Resumption) resume(ctx context.Context, pending []string) []string {
	deadline := r.needs.Now().Add(resumeWait)
	for len(pending) > 0 {
		pending = slices.DeleteFunc(pending, func(session string) bool {
			return r.needs.Seed(session, r.needs.Text(session))
		})
		if len(pending) == 0 || r.needs.Now().After(deadline) {
			break
		}
		select {
		case <-ctx.Done():
			return pending
		case <-r.needs.After(resumeRetry):
		}
	}
	return pending
}

func (r *Resumption) postpone(sessions []string) {
	if err := r.needs.Store.KeepRestartResumes(sessions); err != nil {
		r.needs.Log.Error("self restart: the sessions not resumed could not be kept for the next start", "err", err, "sessions", sessions)
		return
	}
	for _, session := range sessions {
		r.needs.Log.Warn("self restart: the session was not resumed in this run, it stays pending for the next start", "session", session)
		r.needs.Postpone(session)
	}
}
