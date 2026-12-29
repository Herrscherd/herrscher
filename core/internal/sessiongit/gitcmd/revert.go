package gitcmd

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

type revertedView struct {
	Session string `json:"session"`
	Path    string `json:"path"`
}

func (c commands) revert(ctx context.Context, input command.Input) (contracts.Result, error) {
	name, path := input.Get(paramName), input.Get(paramPath)
	reverted, err := c.restore(ctx, name, path, input.Get(paramHash))
	if err != nil {
		return contracts.Result{}, c.explain(ctx, err, revertParams(name, path, err), revertPhrases())
	}
	return marshaled(revertedView{Session: name, Path: reverted})
}

func (c commands) restore(ctx context.Context, name, path, hash string) (string, error) {
	session, err := sessiongit.Find(c.Sessions, name)
	if err != nil {
		return "", err
	}
	return sessiongit.Revert(ctx, session, path, hash)
}

func revertParams(name, path string, err error) clitext.Params {
	params := nameParams(name)
	params[clitext.ParamPath] = termpaint.Escape(path).String()
	if kept, found := errors.AsType[*sessiongit.KeptError](err); found {
		params[clitext.ParamTemp] = termpaint.Escape(kept.Temp).String()
	}
	return params
}

func revertPhrases() []phrase {
	return []phrase{
		{sessiongit.ErrRemote, clitext.SessionGitRemote},
		{sessiongit.ErrNoDir, clitext.SessionGitNoDir},
		{sessiongit.ErrGone, clitext.SessionGitGone},
		{sessiongit.ErrRevertKept, clitext.SessionRevertKept},
		{sessiongit.ErrRevertRestoreFailed, clitext.SessionRevertRestoreFailed},
		{sessiongit.ErrRevertLateWrite, clitext.SessionRevertLateWrite},
		{sessiongit.ErrRevertPath, clitext.SessionRevertBadPath},
		{sessiongit.ErrRevertGitDir, clitext.SessionRevertGitDir},
		{sessiongit.ErrRevertBadHash, clitext.SessionRevertBadHash},
		{sessiongit.ErrRevertAbsent, clitext.SessionRevertAbsent},
		{sessiongit.ErrRevertSymlink, clitext.SessionRevertSymlink},
		{sessiongit.ErrRevertSubmodule, clitext.SessionRevertSubmodule},
		{sessiongit.ErrRevertUntracked, clitext.SessionRevertUntracked},
		{sessiongit.ErrRevertStale, clitext.SessionRevertStale},
		{sessiongit.ErrRevertUnsupportedMode, clitext.SessionRevertUnsupportedMode},
		{sessiongit.ErrRevertMalformedTree, clitext.SessionRevertMalformedTree},
		{sessiongit.ErrRevertFailed, clitext.SessionRevertFailed},
		{sessiongit.ErrRevertUnstaged, clitext.SessionRevertUnstaged},
	}
}
