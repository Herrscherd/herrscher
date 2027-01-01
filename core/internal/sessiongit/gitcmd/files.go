package gitcmd

import (
	"context"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

const (
	defaultFiles = 200
	mostFiles    = 1000
)

func (c commands) files(ctx context.Context, input command.Input) (contracts.Result, error) {
	name := input.Get(paramName)
	list, err := c.listFiles(ctx, name, input.Get(paramQuery), min(cli.Limit(input, paramLimit, defaultFiles), mostFiles))
	if err != nil {
		return contracts.Result{}, c.explain(ctx, err, nameParams(name), filesPhrases())
	}
	return cli.Rendered(list, func(*clitext.Messages, i18n.Language) (string, error) {
		return filesText(list), nil
	}), nil
}

func (c commands) listFiles(ctx context.Context, name, query string, limit int) (sessiondiff.FileList, error) {
	session, err := c.local(name)
	if err != nil {
		return sessiondiff.FileList{}, err
	}
	return sessiondiff.ListFiles(ctx, session.Dir, query, limit)
}

func filesPhrases() []phrase {
	return []phrase{
		{sessiongit.ErrRemote, clitext.SessionChangesRemote},
		{sessiongit.ErrNoDir, clitext.SessionChangesNoDir},
		{sessiondiff.ErrGit, clitext.SessionChangesGit},
	}
}

func filesText(list sessiondiff.FileList) string {
	lines := make([]string, 0, len(list.Files))
	for _, file := range list.Files {
		lines = append(lines, termpaint.Escape(file).String())
	}
	return strings.Join(lines, "\n")
}
