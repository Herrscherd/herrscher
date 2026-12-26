package host

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/localized"
	"github.com/Herrscherd/herrscher/core/termpaint"
)

const (
	defaultBranchMain   = "main"
	defaultBranchMaster = "master"
	gitRejectedMarker   = "[rejected]"
	gitMissingConfigKey = 1
)

var (
	errSessionPushBase       = sessionRefusalError{clitext.SessionPushBase}
	errSessionPushForbidden  = sessionRefusalError{clitext.SessionPushForbidden}
	errSessionPushNoOrigin   = sessionRefusalError{clitext.SessionPushNoOrigin}
	errSessionPushRejected   = sessionRefusalError{clitext.SessionPushRejected}
	errSessionPushRedirected = sessionRefusalError{clitext.SessionPushRedirected}
	errSessionPushFailed     = sessionRefusalError{clitext.SessionPushFailed}
)

type sessionPushView struct {
	Session  string   `json:"session"`
	Branch   string   `json:"branch"`
	Upstream string   `json:"upstream"`
	Pushed   int      `json:"pushed"`
	Warnings []string `json:"warnings,omitempty"`

	staleOriginHead bool
}

func sessionPushVerb(name func(string) contracts.Name, messages *clitext.Messages, lang languageSource, store *state.State) contracts.LeafNode {
	return contracts.Leaf(name("push"), contracts.EffectSend, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		target, err := resolveSessionGit(ctx, messages, lang, store, input.Get(paramName))
		if err != nil {
			return contracts.Result{}, err
		}
		view, err := pushSession(ctx, target)
		if err != nil {
			return contracts.Result{}, sessionPushFailure(messages, target, err)
		}
		if view.staleOriginHead {
			warning, textErr := messages.Text(target.language, clitext.SessionPushStaleOriginHead, nil)
			if textErr != nil {
				return contracts.Result{}, textErr
			}
			view.Warnings = append(view.Warnings, warning)
		}
		b, err := json.Marshal(view)
		return contracts.DataResult(string(b)), err
	}).Bound(sessionRemoteLimit).Access(authz.SessionResource).Reach(contracts.UIReachAll()).Sessions(contracts.SessionAsks).SessionParam(paramName).Param(paramName, clitext.CmdParamSessionName, true)
}

func sessionPushFailure(messages *clitext.Messages, target sessionGitTarget, err error) error {
	reason := checkout.Reason(err)
	if reason == nil || !errors.Is(err, errSessionPushFailed) {
		return localizeFailure(messages, target.language, target.params, err, sessionPushFailures())
	}
	return localized.WrapDetailed(messages, target.language, err, clitext.SessionPushFailed, target.params, func(language i18n.Language) string {
		return termpaint.Escape(messages.CauseDetail(language, reason)).String()
	})
}

func sessionPushFailures() []failureCause {
	return append(
		sessionGitFailures(),
		failureCause{errSessionPushBase, clitext.SessionPushBase},
		failureCause{errSessionPushForbidden, clitext.SessionPushForbidden},
		failureCause{errSessionPushNoOrigin, clitext.SessionPushNoOrigin},
		failureCause{errSessionPushRejected, clitext.SessionPushRejected},
		failureCause{errSessionPushRedirected, clitext.SessionPushRedirected},
		failureCause{errSessionPushFailed, clitext.SessionPushFailed},
	)
}

func pushSession(ctx context.Context, target sessionGitTarget) (sessionPushView, error) {
	branch, err := currentBranch(ctx, target.dir)
	if err != nil {
		return sessionPushView{}, err
	}
	base, baseErr := sessionGitBase(ctx, target.dir, target.session)
	defaults, staleOriginHead, err := defaultBranches(ctx, target.dir, base)
	if err != nil {
		return sessionPushView{}, err
	}
	if slices.Contains(defaults, branch) {
		return sessionPushView{}, errSessionPushBase
	}
	if target.rules.Forbids(branch) {
		return sessionPushView{}, errSessionPushForbidden
	}
	if baseErr != nil {
		return sessionPushView{}, baseErr
	}
	err = requireOrigin(ctx, target.dir)
	if err != nil {
		return sessionPushView{}, err
	}
	remoteCtx, cancel := context.WithTimeout(ctx, sessionRemoteLimit)
	defer cancel()
	err = refuseRedirectedOrigin(remoteCtx, target.dir)
	if err != nil {
		return sessionPushView{}, err
	}
	remoteHead, err := remoteBranchHead(remoteCtx, target.dir, branch)
	if err != nil {
		return sessionPushView{}, err
	}
	pushed, err := pushedCommits(ctx, target.dir, base, remoteHead)
	if err != nil {
		return sessionPushView{}, err
	}
	out, err := checkout.Git(remoteCtx, target.dir, []string{gitenv.NonInteractive}, "push", "--porcelain", "--set-upstream", checkout.OriginRemote, "HEAD:refs/heads/"+branch)
	if err != nil {
		if strings.Contains(out, gitRejectedMarker) {
			return sessionPushView{}, errSessionPushRejected
		}
		return sessionPushView{}, gitFailure(errSessionPushFailed, err)
	}
	return sessionPushView{Session: target.name, Branch: branch, Upstream: checkout.OriginRemote + "/" + branch, Pushed: pushed, staleOriginHead: staleOriginHead}, nil
}

func defaultBranches(ctx context.Context, dir, base string) ([]string, bool, error) {
	names := []string{defaultBranchMain, defaultBranchMaster, strings.TrimPrefix(base, checkout.OriginRemote+"/")}
	resolved, err := sessiondiff.ResolveBase(ctx, dir)
	switch {
	case errors.Is(err, sessiondiff.ErrNoBase):
		return names, false, nil
	case errors.Is(err, sessiondiff.ErrStaleBase):
		return names, true, nil
	case err != nil:
		return nil, false, err
	}
	return append(names, strings.TrimPrefix(resolved, checkout.OriginRemote+"/")), false, nil
}

func requireOrigin(ctx context.Context, dir string) error {
	url, err := checkout.Git(ctx, dir, nil, "config", "--get", "remote."+checkout.OriginRemote+".url")
	if err != nil {
		if checkout.ExitedWith(err, gitMissingConfigKey) {
			return errSessionPushNoOrigin
		}
		return gitFailure(errSessionPushFailed, err)
	}
	if url == "" {
		return errSessionPushNoOrigin
	}
	return nil
}

func refuseRedirectedOrigin(ctx context.Context, dir string) error {
	err := gitenv.RefuseRemoteRedirection(ctx, dir, checkout.OriginRemote)
	var redirection gitenv.RemoteRedirectionError
	switch {
	case errors.As(err, &redirection):
		return errSessionPushRedirected
	case err != nil:
		return gitFailure(errSessionPushFailed, err)
	}
	return nil
}

func remoteBranchHead(ctx context.Context, dir, branch string) (string, error) {
	out, err := checkout.Git(ctx, dir, []string{gitenv.NonInteractive}, "ls-remote", "--heads", checkout.OriginRemote, "refs/heads/"+branch)
	if err != nil {
		return "", gitFailure(errSessionPushFailed, err)
	}
	head, _, _ := strings.Cut(out, "\t")
	return head, nil
}

func pushedCommits(ctx context.Context, dir, base, remoteHead string) (int, error) {
	if remoteHead == "" {
		return countCommits(ctx, dir, base+"..HEAD")
	}
	if !hasCommit(ctx, dir, remoteHead) {
		return 0, errSessionPushRejected
	}
	return countCommits(ctx, dir, remoteHead+"..HEAD")
}

func hasCommit(ctx context.Context, dir, sha string) bool {
	_, err := checkout.Git(ctx, dir, nil, "cat-file", "-e", sha+"^{commit}")
	return err == nil
}
