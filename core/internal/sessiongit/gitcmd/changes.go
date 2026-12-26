package gitcmd

import (
	"context"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/gitref"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit"
)

type changesView struct {
	sessiondiff.Changes

	Session    string `json:"session"`
	BaseSource string `json:"baseSource"`
}

type changesSummaryView struct {
	sessiondiff.Summary

	Session    string `json:"session"`
	BaseSource string `json:"baseSource"`
}

func (c commands) changes(ctx context.Context, input contracts.Input) (contracts.Result, error) {
	name := input.Get(paramName)
	view, err := c.readChanges(ctx, name, input.Bool(paramSummary))
	if err != nil {
		return contracts.Result{}, c.explain(ctx, err, nameParams(name), changesPhrases())
	}
	return marshaled(view)
}

func (c commands) readChanges(ctx context.Context, name string, summarized bool) (any, error) {
	session, err := c.local(name)
	if err != nil {
		return nil, err
	}
	if summarized {
		summary, summaryErr := sessiondiff.Summarize(ctx, session.Dir, session.Base)
		return changesSummaryView{Session: name, BaseSource: baseSource(session), Summary: summary}, summaryErr
	}
	changes, err := sessiondiff.Diff(ctx, session.Dir, session.Base, sessiondiff.DefaultLimits())
	return changesView{Session: name, BaseSource: baseSource(session), Changes: changes}, err
}

func changesPhrases() []phrase {
	return []phrase{
		{sessiongit.ErrRemote, clitext.SessionChangesRemote},
		{sessiongit.ErrNoDir, clitext.SessionChangesNoDir},
		{sessiondiff.ErrNoBase, clitext.SessionChangesNoBase},
		{sessiondiff.ErrStaleBase, clitext.WorktreeBaseStale},
		{sessiondiff.ErrDiffShape, clitext.SessionChangesShape},
		{sessiondiff.ErrGit, clitext.SessionChangesGit},
		{gitref.ErrLooksLikeFlag, clitext.SessionChangesBadBase},
	}
}
