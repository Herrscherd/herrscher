package host

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type sessionGitTarget struct {
	name     string
	dir      string
	session  state.Session
	language i18n.Language
	params   clitext.Params
}

func resolveSessionGit(ctx context.Context, messages *clitext.Messages, lang languageSource, store *state.State, name string) (sessionGitTarget, error) {
	sess, ok := store.FindSession(name)
	if !ok {
		return sessionGitTarget{}, &NotFoundError{Kind: kindSession, Name: name}
	}
	language := clitext.CallerLanguage(ctx, lang)
	params := clitext.Params{clitext.ParamName: escapeLine(name)}
	if sess.Host != "" {
		return sessionGitTarget{}, messages.Failure(language, errSessionGitRemote, clitext.SessionGitRemote, params)
	}
	dir := sessionDir(sess)
	if dir == "" {
		return sessionGitTarget{}, messages.Failure(language, errSessionGitNoDir, clitext.SessionGitNoDir, params)
	}
	if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
		return sessionGitTarget{}, messages.Failure(language, errSessionGitGone, clitext.SessionGitGone, params)
	}
	return sessionGitTarget{name: name, dir: dir, session: sess, language: language, params: params}, nil
}

func currentBranch(ctx context.Context, dir string) (string, error) {
	branch, err := sessiondiff.Branch(ctx, dir)
	if err != nil {
		return "", err
	}
	if branch == "" {
		return "", errSessionGitDetached
	}
	return branch, nil
}

func gitFailure(sentinel, err error) error {
	return fmt.Errorf("%w: %w", sentinel, err)
}

func gitExitCode(err error) (int, bool) {
	var exited *exec.ExitError
	if errors.As(err, &exited) {
		return exited.ExitCode(), true
	}
	return 0, false
}
