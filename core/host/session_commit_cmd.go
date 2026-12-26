package host

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/checkout"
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
	errSessionCommitEmpty     = sessionRefusalError{clitext.SessionCommitEmpty}
	errSessionCommitTooLong   = sessionRefusalError{clitext.SessionCommitTooLong}
	errSessionCommitScope     = sessionRefusalError{clitext.SessionCommitScope}
	errSessionCommitPath      = sessionRefusalError{clitext.SessionCommitBadPath}
	errSessionCommitNothing   = sessionRefusalError{clitext.SessionCommitNothing}
	errSessionCommitFailed    = sessionRefusalError{clitext.SessionCommitFailed}
	errSessionCommitForbidden = sessionRefusalError{clitext.SessionCommitForbidden}
)

type sessionCommitView struct {
	Session string `json:"session"`
	SHA     string `json:"sha"`
	Subject string `json:"subject"`
}

func sessionCommitVerb(name func(string) contracts.Name, messages *clitext.Messages, lang languageSource, store *state.State) contracts.LeafNode {
	return contracts.Leaf(name("commit"), contracts.EffectWrite, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		ctx, cancel := context.WithTimeout(ctx, sessionGitLimit)
		defer cancel()
		target, err := resolveSessionGit(ctx, messages, lang, store, input.Get(paramName))
		if err != nil {
			return contracts.Result{}, err
		}
		view, err := commitSession(ctx, target, input)
		if err != nil {
			return contracts.Result{}, localizeFailure(messages, target.language, commitFailureParams(target, err), err, sessionCommitFailures())
		}
		b, err := json.Marshal(view)
		return contracts.DataResult(string(b)), err
	}).Bound(sessionGitLimit).Access(authz.SessionResource).Reach(contracts.UIReachAll()).Sessions(contracts.SessionAsks).SessionParam(paramName).Param(paramName, clitext.CmdParamSessionName, true).ValueParam(paramCommitMessage, clitext.CmdParamSessionCommitMessage, true).Param(paramCommitAll, clitext.CmdParamSessionCommitAll, false)
}

func sessionCommitFailures() []failureCause {
	return append(
		sessionGitFailures(),
		failureCause{errSessionCommitEmpty, clitext.SessionCommitEmpty},
		failureCause{errSessionCommitTooLong, clitext.SessionCommitTooLong},
		failureCause{errSessionCommitScope, clitext.SessionCommitScope},
		failureCause{errSessionCommitPath, clitext.SessionCommitBadPath},
		failureCause{errSessionCommitNothing, clitext.SessionCommitNothing},
		failureCause{errSessionCommitFailed, clitext.SessionCommitFailed},
		failureCause{errSessionCommitForbidden, clitext.SessionCommitForbidden},
	)
}

func commitFailureParams(target sessionGitTarget, err error) clitext.Params {
	if !errors.Is(err, errSessionCommitTooLong) {
		return target.params
	}
	params := maps.Clone(target.params)
	params[clitext.ParamLimit] = strconv.Itoa(commitMessageLimit)
	return params
}

func commitSession(ctx context.Context, target sessionGitTarget, input contracts.Input) (sessionCommitView, error) {
	message := strings.TrimSpace(input.Get(paramCommitMessage))
	if message == "" {
		return sessionCommitView{}, errSessionCommitEmpty
	}
	if len(message) > commitMessageLimit {
		return sessionCommitView{}, errSessionCommitTooLong
	}
	branch, err := currentBranch(ctx, target.dir)
	if err != nil {
		return sessionCommitView{}, err
	}
	defaults, _, err := sessiondiff.DefaultBranches(ctx, target.dir, "")
	if err != nil {
		return sessionCommitView{}, err
	}
	if target.rules.Forbids(branch, defaults...) {
		return sessionCommitView{}, errSessionCommitForbidden
	}
	pathspec, err := commitPathspec(input)
	if err != nil {
		return sessionCommitView{}, err
	}
	if _, err = checkout.Git(ctx, target.dir, nil, append([]string{"add", "--all", "--"}, pathspec...)...); err != nil {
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
	if _, err = checkout.Git(ctx, target.dir, nil, commitArgs...); err != nil {
		return sessionCommitView{}, gitFailure(errSessionCommitFailed, err)
	}
	return lastCommit(ctx, target.dir, target.name)
}

func commitPathspec(input contracts.Input) ([]string, error) {
	all := input.Bool(paramCommitAll)
	if all == (len(input.Rest) > 0) {
		return nil, errSessionCommitScope
	}
	if all {
		return []string{commitAllPathspec}, nil
	}
	pathspec := make([]string, 0, len(input.Rest))
	for _, raw := range input.Rest {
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
	_, err := checkout.Git(ctx, dir, nil, append([]string{"diff", "--cached", "--quiet", "--"}, pathspec...)...)
	if err == nil {
		return false, nil
	}
	if checkout.ExitedWith(err, gitDiffChanged) {
		return true, nil
	}
	return false, gitFailure(errSessionCommitFailed, err)
}

func lastCommit(ctx context.Context, dir, name string) (sessionCommitView, error) {
	out, err := checkout.Git(ctx, dir, nil, "log", "--max-count=1", commitSummaryFormat, "HEAD")
	if err != nil {
		return sessionCommitView{}, gitFailure(errSessionCommitFailed, err)
	}
	sha, subject, found := strings.Cut(out, gitLogSep)
	if !found {
		return sessionCommitView{}, errSessionCommitFailed
	}
	return sessionCommitView{Session: name, SHA: sha, Subject: subject}, nil
}
