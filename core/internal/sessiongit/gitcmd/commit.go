package gitcmd

import (
	"context"
	"errors"
	"strconv"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit"
)

type committedView struct {
	Session string `json:"session"`
	SHA     string `json:"sha"`
	Subject string `json:"subject"`
}

func (c commands) commit(ctx context.Context, input command.Input) (contracts.Result, error) {
	ctx, cancel := context.WithTimeout(ctx, c.CommitLimit)
	defer cancel()
	name := input.Get(paramName)
	draft := sessiongit.Draft{Message: input.Get(paramMessage), All: input.Bool(paramAll), Paths: input.Rest}
	committed, err := c.record(ctx, name, draft)
	if err != nil {
		return contracts.Result{}, c.explain(ctx, err, commitParams(name, err), commitPhrases())
	}
	return marshaled(committedView{Session: name, SHA: committed.SHA, Subject: committed.Subject})
}

func (c commands) record(ctx context.Context, name string, draft sessiongit.Draft) (sessiongit.Committed, error) {
	session, err := sessiongit.Find(c.Sessions, name)
	if err != nil {
		return sessiongit.Committed{}, err
	}
	return sessiongit.Commit(ctx, session, draft)
}

func commitParams(name string, err error) clitext.Params {
	params := nameParams(name)
	if errors.Is(err, sessiongit.ErrCommitTooLong) {
		params[clitext.ParamLimit] = strconv.Itoa(sessiongit.CommitMessageLimit)
	}
	return params
}

func commitPhrases() []phrase {
	return append(
		checkoutPhrases(),
		phrase{sessiongit.ErrCommitEmpty, clitext.SessionCommitEmpty},
		phrase{sessiongit.ErrCommitTooLong, clitext.SessionCommitTooLong},
		phrase{sessiongit.ErrCommitScope, clitext.SessionCommitScope},
		phrase{sessiongit.ErrCommitPath, clitext.SessionCommitBadPath},
		phrase{sessiongit.ErrCommitNothing, clitext.SessionCommitNothing},
		phrase{sessiongit.ErrCommitFailed, clitext.SessionCommitFailed},
		phrase{sessiongit.ErrCommitForbidden, clitext.SessionCommitForbidden},
	)
}
