package host

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/localreview"
	"github.com/Herrscherd/herrscher/core/internal/reviewview"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/sessionstore"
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

func newLocalReviews(store *state.State) *localreview.Desk {
	return localreview.NewDesk(localreview.Needs{
		Sessions: sessionstore.Reviews{Store: store},
		Head:     sessionCheckouts{store: store}.head,
		Clock:    time.Now,
	})
}

func (c sessionCheckouts) head(ctx context.Context, name string) (string, error) {
	sess, ok := c.store.FindSession(name)
	if !ok {
		return "", &localreview.UnknownSessionError{Session: name}
	}
	checkout := gitCheckoutOf(sess)
	if err := checkout.Local(); err != nil {
		return "", reviewFault(err)
	}
	commit, err := sessiondiff.Head(ctx, checkout.Dir)
	return commit, reviewFault(err)
}

func reviewFault(err error) error {
	switch {
	case errors.Is(err, sessiongit.ErrRemote):
		return localreview.ErrRemote
	case errors.Is(err, sessiongit.ErrNoDir):
		return localreview.ErrNoWorktree
	case errors.Is(err, sessiondiff.ErrGit):
		return fmt.Errorf("%w: %w", localreview.ErrUnreadable, err)
	}
	return err
}

func reviewOfCheckout(reviews *localreview.Desk) func(context.Context, sessiongit.Session) reviewview.Local {
	return func(ctx context.Context, checkout sessiongit.Session) reviewview.Local {
		return reviews.View(ctx, checkout.Name)
	}
}
