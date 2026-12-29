package gitcmd

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/gitref"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit"
)

type commitsView struct {
	sessiondiff.CommitList

	Session    string `json:"session"`
	BaseSource string `json:"baseSource"`
}

func (c commands) commits(ctx context.Context, input command.Input) (contracts.Result, error) {
	name := input.Get(paramName)
	view, err := c.readCommits(ctx, name)
	if err != nil {
		return contracts.Result{}, c.explain(ctx, err, nameParams(name), commitsPhrases())
	}
	return marshaled(view)
}

func (c commands) readCommits(ctx context.Context, name string) (commitsView, error) {
	session, err := c.local(name)
	if err != nil {
		return commitsView{}, err
	}
	commits, err := sessiondiff.Commits(ctx, session.Dir, session.Base)
	return commitsView{Session: name, BaseSource: baseSource(session), CommitList: commits}, err
}

func commitsPhrases() []phrase {
	return []phrase{
		{sessiongit.ErrRemote, clitext.SessionCommitsRemote},
		{sessiongit.ErrNoDir, clitext.SessionCommitsNoDir},
		{sessiondiff.ErrNoBase, clitext.SessionChangesNoBase},
		{sessiondiff.ErrStaleBase, clitext.WorktreeBaseStale},
		{sessiondiff.ErrDiffShape, clitext.SessionCommitsShape},
		{sessiondiff.ErrGit, clitext.SessionCommitsGit},
		{gitref.ErrLooksLikeFlag, clitext.SessionCommitsBadBase},
	}
}
