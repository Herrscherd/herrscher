package host

import (
	"context"
	"encoding/json"
	"path"
	"path/filepath"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	paramCommitMessage  = "message"
	paramCommitAll      = "all"
	commitMessageLimit  = 4096
	commitAllPathspec   = "."
	commitSummaryFormat = "--format=%h%x00%s"
	gitDiffChanged      = 1
)

var (
	errSessionCommitEmpty   = sessionPRError{clitext.SessionCommitEmpty}
	errSessionCommitTooLong = sessionPRError{clitext.SessionCommitTooLong}
	errSessionCommitScope   = sessionPRError{clitext.SessionCommitScope}
	errSessionCommitPath    = sessionPRError{clitext.SessionCommitBadPath}
	errSessionCommitNothing = sessionPRError{clitext.SessionCommitNothing}
	errSessionCommitFailed  = sessionPRError{clitext.SessionCommitFailed}
)

type sessionCommitView struct {
	Session string `json:"session"`
	SHA     string `json:"sha"`
	Subject string `json:"subject"`
}

func sessionCommitVerb(messages *clitext.Messages, lang languageSource, store *state.State) contracts.Cmd {
	return contracts.New(nsSession, "commit").Access(nsSession, contracts.LevelWrite).
		Help(clitext.CmdHelpSessionCommit).
		Param(paramName, clitext.CmdParamSessionCommitName, true).
		ValueParam(paramCommitMessage, clitext.CmdParamSessionCommitMessage, true).
		Param(paramCommitAll, clitext.CmdParamSessionCommitAll, false).
		Do(func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
			target, err := resolveSessionGit(ctx, messages, lang, store, in.Get(paramName))
			if err != nil {
				return contracts.Result{}, err
			}
			view, err := commitSession(ctx, target, in)
			if err != nil {
				return contracts.Result{}, localizeFailure(messages, target.language, target.params, err, sessionCommitFailures())
			}
			b, err := json.Marshal(view)
			return contracts.DataResult(string(b)), err
		})
}

func sessionCommitFailures() []failureCause {
	return []failureCause{
		{errSessionGitDetached, clitext.SessionGitDetached},
		{errSessionCommitEmpty, clitext.SessionCommitEmpty},
		{errSessionCommitTooLong, clitext.SessionCommitTooLong},
		{errSessionCommitScope, clitext.SessionCommitScope},
		{errSessionCommitPath, clitext.SessionCommitBadPath},
		{errSessionCommitNothing, clitext.SessionCommitNothing},
		{errSessionCommitFailed, clitext.SessionCommitFailed},
		{errSessionGitRead, clitext.SessionGitRead},
		{sessiondiff.ErrGit, clitext.SessionGitNotRepo},
	}
}

func commitSession(ctx context.Context, target sessionGitTarget, in contracts.Input) (sessionCommitView, error) {
	message := strings.TrimSpace(in.Get(paramCommitMessage))
	if message == "" {
		return sessionCommitView{}, errSessionCommitEmpty
	}
	if len(message) > commitMessageLimit {
		return sessionCommitView{}, errSessionCommitTooLong
	}
	if _, err := currentBranch(ctx, target.dir); err != nil {
		return sessionCommitView{}, err
	}
	pathspec, err := commitPathspec(in)
	if err != nil {
		return sessionCommitView{}, err
	}
	if _, err := prGit(ctx, target.dir, nil, append([]string{"add", "--all", "--"}, pathspec...)...); err != nil {
		return sessionCommitView{}, gitFailure(errSessionCommitFailed, err)
	}
	staged, err := hasStagedChanges(ctx, target.dir, pathspec)
	if err != nil {
		return sessionCommitView{}, err
	}
	if !staged {
		return sessionCommitView{}, errSessionCommitNothing
	}
	commitArgs := append([]string{"-c", "user.useConfigOnly=true", "commit", "--quiet", "--only", "-m", message, "--"}, pathspec...)
	if _, err := prGit(ctx, target.dir, nil, commitArgs...); err != nil {
		return sessionCommitView{}, gitFailure(errSessionCommitFailed, err)
	}
	return lastCommit(ctx, target.dir, target.name)
}

func commitPathspec(in contracts.Input) ([]string, error) {
	all := in.Bool(paramCommitAll)
	if all == (len(in.Rest) > 0) {
		return nil, errSessionCommitScope
	}
	if all {
		return []string{commitAllPathspec}, nil
	}
	pathspec := make([]string, 0, len(in.Rest))
	for _, raw := range in.Rest {
		clean, err := commitPath(raw)
		if err != nil {
			return nil, err
		}
		pathspec = append(pathspec, clean)
	}
	return pathspec, nil
}

func commitPath(raw string) (string, error) {
	if raw == "" || filepath.IsAbs(raw) || strings.HasPrefix(raw, "-") || strings.HasPrefix(raw, ":") {
		return "", errSessionCommitPath
	}
	clean := path.Clean(filepath.ToSlash(raw))
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") {
		return "", errSessionCommitPath
	}
	return clean, nil
}

func hasStagedChanges(ctx context.Context, dir string, pathspec []string) (bool, error) {
	_, err := prGit(ctx, dir, nil, append([]string{"diff", "--cached", "--quiet", "--"}, pathspec...)...)
	if err == nil {
		return false, nil
	}
	if code, ok := gitExitCode(err); ok && code == gitDiffChanged {
		return true, nil
	}
	return false, gitFailure(errSessionCommitFailed, err)
}

func lastCommit(ctx context.Context, dir, name string) (sessionCommitView, error) {
	out, err := prGit(ctx, dir, nil, "log", "--max-count=1", commitSummaryFormat, "HEAD")
	if err != nil {
		return sessionCommitView{}, gitFailure(errSessionCommitFailed, err)
	}
	sha, subject, found := strings.Cut(out, gitLogSep)
	if !found {
		return sessionCommitView{}, errSessionCommitFailed
	}
	return sessionCommitView{Session: name, SHA: sha, Subject: subject}, nil
}
