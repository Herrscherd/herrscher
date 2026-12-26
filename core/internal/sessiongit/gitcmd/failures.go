package gitcmd

import (
	"context"
	"errors"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/gitref"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit"
)

type phrase struct {
	cause error
	key   clitext.Key
}

func (c commands) explain(ctx context.Context, err error, params clitext.Params, phrases []phrase) error {
	if unknown, found := errors.AsType[*sessiongit.UnknownSessionError](err); found {
		return c.UnknownSession(unknown.Session)
	}
	language := c.language(ctx)
	if found, failure := c.Messages.RefusalFailure(language, err); found {
		return failure
	}
	for _, known := range phrases {
		if errors.Is(err, known.cause) {
			return c.Messages.Failure(language, err, known.key, params)
		}
	}
	return err
}

func checkoutPhrases() []phrase {
	return []phrase{
		{sessiongit.ErrRemote, clitext.SessionGitRemote},
		{sessiongit.ErrNoDir, clitext.SessionGitNoDir},
		{sessiongit.ErrGone, clitext.SessionGitGone},
		{sessiongit.ErrDetached, clitext.SessionGitDetached},
		{sessiondiff.ErrNoBase, clitext.SessionChangesNoBase},
		{sessiondiff.ErrStaleBase, clitext.WorktreeBaseStale},
		{gitref.ErrLooksLikeFlag, clitext.SessionGitBadBase},
		{sessiondiff.ErrGit, clitext.SessionGitNotRepo},
		{sessiongit.ErrRead, clitext.SessionGitRead},
	}
}
