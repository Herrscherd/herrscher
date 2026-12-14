package host

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	defaultBranchMain   = "main"
	defaultBranchMaster = "master"
	gitRejectedMarker   = "[rejected]"
)

var (
	errSessionPushBase     = sessionPRError{clitext.SessionPushBase}
	errSessionPushNoOrigin = sessionPRError{clitext.SessionPushNoOrigin}
	errSessionPushRejected = sessionPRError{clitext.SessionPushRejected}
	errSessionPushFailed   = sessionPRError{clitext.SessionPushFailed}
)

type sessionPushView struct {
	Session  string `json:"session"`
	Branch   string `json:"branch"`
	Upstream string `json:"upstream"`
	Pushed   int    `json:"pushed"`
}

func sessionPushVerb(messages *clitext.Messages, lang languageSource, store *state.State) contracts.Cmd {
	return contracts.New(nsSession, "push").Access(nsSession, contracts.LevelSend).
		Help(clitext.CmdHelpSessionPush).
		Param(paramName, clitext.CmdParamSessionPushName, true).
		Do(func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
			target, err := resolveSessionGit(ctx, messages, lang, store, in.Get(paramName))
			if err != nil {
				return contracts.Result{}, err
			}
			view, err := pushSession(ctx, target)
			if err != nil {
				return contracts.Result{}, localizeFailure(messages, target.language, target.params, err, sessionPushFailures())
			}
			b, err := json.Marshal(view)
			return contracts.DataResult(string(b)), err
		})
}

func sessionPushFailures() []failureCause {
	return append(sessionGitFailures(),
		failureCause{errSessionPushBase, clitext.SessionPushBase},
		failureCause{errSessionPushNoOrigin, clitext.SessionPushNoOrigin},
		failureCause{errSessionPushRejected, clitext.SessionPushRejected},
		failureCause{errSessionPushFailed, clitext.SessionPushFailed},
	)
}

func pushSession(ctx context.Context, target sessionGitTarget) (sessionPushView, error) {
	branch, err := currentBranch(ctx, target.dir)
	if err != nil {
		return sessionPushView{}, err
	}
	base, err := sessionGitBase(ctx, target.dir, target.session)
	if err != nil {
		return sessionPushView{}, err
	}
	if slices.Contains(protectedBranches(ctx, target.dir, base), branch) {
		return sessionPushView{}, errSessionPushBase
	}
	if err := requireOrigin(ctx, target.dir); err != nil {
		return sessionPushView{}, err
	}
	upstream, err := upstreamOf(ctx, target.dir, branch)
	if err != nil {
		return sessionPushView{}, err
	}
	toPush := base + "..HEAD"
	if upstream != "" {
		toPush = upstream + "..HEAD"
	}
	pushed, err := countCommits(ctx, target.dir, toPush)
	if err != nil {
		return sessionPushView{}, err
	}
	out, err := prGit(ctx, target.dir, nil, "push", "--porcelain", "--set-upstream", originRemote, "HEAD:refs/heads/"+branch)
	if err != nil {
		if strings.Contains(out, gitRejectedMarker) {
			return sessionPushView{}, errSessionPushRejected
		}
		return sessionPushView{}, gitFailure(errSessionPushFailed, err)
	}
	return sessionPushView{Session: target.name, Branch: branch, Upstream: originRemote + "/" + branch, Pushed: pushed}, nil
}

func protectedBranches(ctx context.Context, dir, base string) []string {
	names := []string{defaultBranchMain, defaultBranchMaster, strings.TrimPrefix(base, originRemote+"/")}
	if resolved, err := sessiondiff.ResolveBase(ctx, dir); err == nil {
		names = append(names, strings.TrimPrefix(resolved, originRemote+"/"))
	}
	return names
}

func requireOrigin(ctx context.Context, dir string) error {
	url, err := prGit(ctx, dir, nil, "config", "--get", "remote."+originRemote+".url")
	if err != nil {
		if code, ok := gitExitCode(err); ok && code == gitMissingKey {
			return errSessionPushNoOrigin
		}
		return gitFailure(errSessionPushFailed, err)
	}
	if url == "" {
		return errSessionPushNoOrigin
	}
	return nil
}
