package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv"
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
	errSessionGitRemote   = sessionPRError{clitext.SessionGitRemote}
	errSessionGitNoDir    = sessionPRError{clitext.SessionGitNoDir}
	errSessionGitGone     = sessionPRError{clitext.SessionWorkdirGone}
	errSessionGitDetached = sessionPRError{clitext.SessionGitDetached}
	errSessionGitRead     = sessionPRError{clitext.SessionGitRead}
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

func sessionGitVerb(messages *clitext.Messages, lang languageSource, store *state.State) contracts.Cmd {
	return contracts.New(nsSession, "git").Reads().Reach(contracts.UIReachAll()).
		Help(clitext.CmdHelpSessionGit).
		Param(paramName, clitext.CmdParamSessionGitName, true).
		Do(func(ctx context.Context, in contracts.Input) (contracts.Result, error) {
			name := in.Get(paramName)
			sess, ok := store.FindSession(name)
			if !ok {
				return contracts.Result{}, &NotFoundError{Kind: kindSession, Name: name}
			}
			language := clitext.CallerLanguage(ctx, lang)
			params := clitext.Params{clitext.ParamName: escapeLine(name)}
			if sess.Host != "" {
				return contracts.Result{}, messages.Failure(language, errSessionGitRemote, clitext.SessionGitRemote, params)
			}
			dir := sessionDir(sess)
			if dir == "" {
				return contracts.Result{}, messages.Failure(language, errSessionGitNoDir, clitext.SessionGitNoDir, params)
			}
			if _, err := os.Stat(dir); errors.Is(err, fs.ErrNotExist) {
				return contracts.Result{}, messages.Failure(language, errSessionGitGone, clitext.SessionWorkdirGone, params)
			}
			view, err := readSessionGit(ctx, name, dir, sess)
			if err != nil {
				return contracts.Result{}, sessionGitFailure(messages, language, params, err)
			}
			b, err := json.Marshal(view)
			return contracts.DataResult(string(b)), err
		})
}

func sessionGitFailure(messages *clitext.Messages, language i18n.Language, params clitext.Params, err error) error {
	switch {
	case errors.Is(err, errSessionGitDetached):
		return messages.Failure(language, err, clitext.SessionGitDetached, params)
	case errors.Is(err, sessiondiff.ErrNoBase):
		return messages.Failure(language, err, clitext.SessionGitNoBase, params)
	case errors.Is(err, gitref.ErrLooksLikeFlag):
		return messages.Failure(language, err, clitext.SessionGitBadBase, params)
	case errors.Is(err, sessiondiff.ErrGit):
		return messages.Failure(language, err, clitext.SessionGitNotRepo, params)
	case errors.Is(err, errSessionGitRead):
		return messages.Failure(language, err, clitext.SessionGitRead, params)
	default:
		return err
	}
}

func readSessionGit(ctx context.Context, name, dir string, sess state.Session) (sessionGitView, error) {
	branch, err := sessiondiff.Branch(ctx, dir)
	if err != nil {
		return sessionGitView{}, err
	}
	if branch == "" {
		return sessionGitView{}, errSessionGitDetached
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
	base := sess.Base
	if base == "" {
		resolved, err := sessiondiff.ResolveBase(ctx, dir)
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
	ref := "refs/remotes/" + originRemote + "/" + branch
	out, err := prGit(ctx, dir, nil, "for-each-ref", "--format=%(refname)", ref)
	if err != nil {
		return "", gitReadError(err)
	}
	if !slices.Contains(strings.Split(out, "\n"), ref) {
		return "", nil
	}
	return originRemote + "/" + branch, nil
}

func countCommits(ctx context.Context, dir, commitRange string) (int, error) {
	out, err := prGit(ctx, dir, nil, "rev-list", "--count", gitenv.EndOfOptions, commitRange)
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
	out, err := prGit(ctx, dir, nil, "log", "--max-count="+strconv.Itoa(gitLogLimit), gitLogFormat, gitenv.EndOfOptions, commitRange)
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
