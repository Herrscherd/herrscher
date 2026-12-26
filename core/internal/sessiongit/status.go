package sessiongit

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/checkout"
)

const (
	logLimit  = 50
	logFormat = "--format=%h%x00%s%x00%an%x00%aI"
	logSep    = "\x00"
	logFields = 4
)

// Status is where the branch of a session stands: Ahead and Behind count from its upstream, or Ahead from the base when it has none.
type Status struct {
	Branch     string
	Base       string
	Upstream   string
	Ahead      int
	Behind     int
	BaseAhead  int
	BaseBehind int
	Unpushed   []LoggedCommit
}

// LoggedCommit is one commit of the history of a branch.
type LoggedCommit struct {
	SHA     string
	Subject string
	Author  string
	Date    time.Time
}

// Read returns where the branch of session stands, with its last commits that are not pushed.
func Read(ctx context.Context, session Session) (Status, error) {
	if err := session.Present(); err != nil {
		return Status{}, err
	}
	branch, err := session.branch(ctx)
	if err != nil {
		return Status{}, err
	}
	base, err := session.base(ctx)
	if err != nil {
		return Status{}, err
	}
	upstream, err := upstreamOf(ctx, session.Dir, branch)
	if err != nil {
		return Status{}, err
	}
	return readAgainst(ctx, session.Dir, Status{Branch: branch, Base: base, Upstream: upstream})
}

func readAgainst(ctx context.Context, dir string, status Status) (Status, error) {
	var err error
	if status.BaseAhead, err = countCommits(ctx, dir, status.Base+"..HEAD"); err != nil {
		return Status{}, err
	}
	if status.BaseBehind, err = countCommits(ctx, dir, "HEAD.."+status.Base); err != nil {
		return Status{}, err
	}
	toPush := status.Base + "..HEAD"
	status.Ahead = status.BaseAhead
	if status.Upstream != "" {
		toPush = status.Upstream + "..HEAD"
		if status.Ahead, err = countCommits(ctx, dir, toPush); err != nil {
			return Status{}, err
		}
		if status.Behind, err = countCommits(ctx, dir, "HEAD.."+status.Upstream); err != nil {
			return Status{}, err
		}
	}
	if status.Unpushed, err = unpushedCommits(ctx, dir, toPush); err != nil {
		return Status{}, err
	}
	return status, nil
}

func upstreamOf(ctx context.Context, dir, branch string) (string, error) {
	ref := "refs/remotes/" + onOrigin(branch)
	out, err := checkout.Git(ctx, dir, nil, "for-each-ref", "--format=%(refname)", ref)
	if err != nil {
		return "", failure(ErrRead, err)
	}
	if !slices.Contains(strings.Split(out, "\n"), ref) {
		return "", nil
	}
	return onOrigin(branch), nil
}

func countCommits(ctx context.Context, dir, commitRange string) (int, error) {
	return readCount(ctx, dir, nil, "rev-list", "--count", gitenv.EndOfOptions, commitRange)
}

func readCount(ctx context.Context, dir string, env []string, args ...string) (int, error) {
	out, err := checkout.Git(ctx, dir, env, args...)
	if err != nil {
		return 0, failure(ErrRead, err)
	}
	count, err := strconv.Atoi(out)
	if err != nil {
		return 0, failure(ErrRead, err)
	}
	return count, nil
}

func unpushedCommits(ctx context.Context, dir, commitRange string) ([]LoggedCommit, error) {
	out, err := checkout.Git(ctx, dir, nil, "log", "--max-count="+strconv.Itoa(logLimit), logFormat, gitenv.EndOfOptions, commitRange)
	if err != nil {
		return nil, failure(ErrRead, err)
	}
	commits := []LoggedCommit{}
	if out == "" {
		return commits, nil
	}
	for _, line := range strings.Split(out, "\n") {
		commit, err := parseCommit(line)
		if err != nil {
			return nil, err
		}
		commits = append(commits, commit)
	}
	return commits, nil
}

func parseCommit(line string) (LoggedCommit, error) {
	fields := strings.Split(line, logSep)
	if len(fields) != logFields {
		return LoggedCommit{}, ErrRead
	}
	date, err := time.Parse(time.RFC3339, fields[3])
	if err != nil {
		return LoggedCommit{}, failure(ErrRead, err)
	}
	return LoggedCommit{SHA: fields[0], Subject: fields[1], Author: fields[2], Date: date}, nil
}
