package host

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/gitref"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const (
	gitLogLimit  = 50
	gitLogFormat = "--format=%h%x00%s%x00%an%x00%aI"
	gitLogSep    = "\x00"
	gitLogFields = 4
)

var (
	errSessionGitRemote   = sessionRefusalError{clitext.SessionGitRemote}
	errSessionGitNoDir    = sessionRefusalError{clitext.SessionGitNoDir}
	errSessionGitGone     = sessionRefusalError{clitext.SessionGitGone}
	errSessionGitDetached = sessionRefusalError{clitext.SessionGitDetached}
	errSessionGitRead     = sessionRefusalError{clitext.SessionGitRead}
)

type sessionGitView struct {
	Session    string          `json:"session"`
	Branch     string          `json:"branch"`
	Base       string          `json:"base"`
	BaseSource string          `json:"baseSource"`
	Upstream   string          `json:"upstream"`
	Pushed     bool            `json:"pushed"`
	Ahead      int             `json:"ahead"`
	Behind     int             `json:"behind"`
	BaseAhead  int             `json:"baseAhead"`
	BaseBehind int             `json:"baseBehind"`
	Unpushed   []gitCommitView `json:"unpushed"`
}

type gitCommitView struct {
	SHA     string    `json:"sha"`
	Subject string    `json:"subject"`
	Author  string    `json:"author"`
	Date    time.Time `json:"date"`
}

func sessionGitVerb(name func(string) contracts.Name, messages *clitext.Messages, lang languageSource, store *state.State) contracts.LeafNode {
	return contracts.Leaf(name("git"), contracts.EffectRead, func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
		target, err := resolveSessionGit(ctx, messages, lang, store, in.Get(paramName))
		if err != nil {
			return contracts.Result{}, err
		}
		view, err := readSessionGit(ctx, target.name, target.dir, target.session)
		if err != nil {
			return contracts.Result{}, localizeFailure(messages, target.language, target.params, err, sessionGitFailures())
		}
		b, err := json.Marshal(view)
		return contracts.DataResult(string(b)), err
	}).Reach(contracts.UIReachAll()).Sessions(contracts.SessionAsks).SessionParam(paramName).Param(paramName, clitext.CmdParamSessionName, true)
}

func sessionGitFailures() []failureCause {
	return []failureCause{
		{errSessionGitDetached, clitext.SessionGitDetached},
		{sessiondiff.ErrNoBase, clitext.SessionChangesNoBase},
		{sessiondiff.ErrStaleBase, clitext.WorktreeBaseStale},
		{gitref.ErrLooksLikeFlag, clitext.SessionGitBadBase},
		{sessiondiff.ErrGit, clitext.SessionGitNotRepo},
		{errSessionGitRead, clitext.SessionGitRead},
	}
}

func readSessionGit(ctx context.Context, name, dir string, sess state.Session) (sessionGitView, error) {
	branch, err := currentBranch(ctx, dir)
	if err != nil {
		return sessionGitView{}, err
	}
	base, err := sessionGitBase(ctx, dir, sess)
	if err != nil {
		return sessionGitView{}, err
	}
	upstream, err := upstreamOf(ctx, dir, branch)
	if err != nil {
		return sessionGitView{}, err
	}
	view := sessionGitView{Session: name, Branch: branch, Base: base, BaseSource: baseSource(sess), Upstream: upstream, Pushed: upstream != ""}
	if view.BaseAhead, err = countCommits(ctx, dir, base+"..HEAD"); err != nil {
		return sessionGitView{}, err
	}
	if view.BaseBehind, err = countCommits(ctx, dir, "HEAD.."+base); err != nil {
		return sessionGitView{}, err
	}
	toPush := base + "..HEAD"
	view.Ahead = view.BaseAhead
	if upstream != "" {
		toPush = upstream + "..HEAD"
		if view.Ahead, err = countCommits(ctx, dir, toPush); err != nil {
			return sessionGitView{}, err
		}
		if view.Behind, err = countCommits(ctx, dir, "HEAD.."+upstream); err != nil {
			return sessionGitView{}, err
		}
	}
	if view.Unpushed, err = unpushedCommits(ctx, dir, toPush); err != nil {
		return sessionGitView{}, err
	}
	return view, nil
}

func sessionGitBase(ctx context.Context, dir string, sess state.Session) (string, error) {
	return sessionBaseWith(sess, func() (string, error) {
		return sessiondiff.ResolveBase(ctx, dir)
	})
}

func sessionBaseWith(sess state.Session, resolve func() (string, error)) (string, error) {
	base := sess.Base
	if base == "" {
		resolved, err := resolve()
		if err != nil {
			return "", err
		}
		base = resolved
	}
	if err := gitref.CheckBase(base); err != nil {
		return "", err
	}
	return base, nil
}

func upstreamOf(ctx context.Context, dir, branch string) (string, error) {
	ref := "refs/remotes/" + checkout.OriginRemote + "/" + branch
	out, err := checkout.Git(ctx, dir, nil, "for-each-ref", "--format=%(refname)", ref)
	if err != nil {
		return "", gitReadError(err)
	}
	if !slices.Contains(strings.Split(out, "\n"), ref) {
		return "", nil
	}
	return checkout.OriginRemote + "/" + branch, nil
}

func countCommits(ctx context.Context, dir, commitRange string) (int, error) {
	out, err := checkout.Git(ctx, dir, nil, "rev-list", "--count", gitenv.EndOfOptions, commitRange)
	if err != nil {
		return 0, gitReadError(err)
	}
	count, err := strconv.Atoi(out)
	if err != nil {
		return 0, gitReadError(err)
	}
	return count, nil
}

func unpushedCommits(ctx context.Context, dir, commitRange string) ([]gitCommitView, error) {
	out, err := checkout.Git(ctx, dir, nil, "log", "--max-count="+strconv.Itoa(gitLogLimit), gitLogFormat, gitenv.EndOfOptions, commitRange)
	if err != nil {
		return nil, gitReadError(err)
	}
	commits := []gitCommitView{}
	if out == "" {
		return commits, nil
	}
	for _, line := range strings.Split(out, "\n") {
		commit, err := parseGitCommit(line)
		if err != nil {
			return nil, err
		}
		commits = append(commits, commit)
	}
	return commits, nil
}

func parseGitCommit(line string) (gitCommitView, error) {
	fields := strings.Split(line, gitLogSep)
	if len(fields) != gitLogFields {
		return gitCommitView{}, errSessionGitRead
	}
	date, err := time.Parse(time.RFC3339, fields[3])
	if err != nil {
		return gitCommitView{}, gitReadError(err)
	}
	return gitCommitView{SHA: fields[0], Subject: fields[1], Author: fields[2], Date: date}, nil
}

func gitReadError(err error) error {
	return fmt.Errorf("%w: %w", errSessionGitRead, err)
}
