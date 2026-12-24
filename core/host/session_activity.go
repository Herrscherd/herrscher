package host

import (
	"context"
	"log/slog"
	"strconv"
	"strings"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func messageCount(ctx context.Context, folds *transcripts.Cache, path string) *int {
	tally, complete := folds.TallyWithin(ctx, path)
	if !complete || tally.Entries == 0 {
		return nil
	}
	count := tally.Messages
	return &count
}

type repoBases struct {
	resolved map[string]repoBaseResolution
}

type repoBaseResolution struct {
	base string
	err  error
}

func newRepoBases() *repoBases {
	return &repoBases{resolved: make(map[string]repoBaseResolution)}
}

func (bases *repoBases) sessionBase(ctx context.Context, dir string, sess state.Session) (string, error) {
	return sessionBaseWith(sess, func() (string, error) {
		repo, err := gitCommonDir(ctx, dir)
		if err != nil {
			return "", err
		}
		hit, ok := bases.resolved[repo]
		if !ok {
			base, err := sessiondiff.ResolveBase(ctx, dir)
			hit = repoBaseResolution{base: base, err: err}
			bases.resolved[repo] = hit
		}
		return hit.base, hit.err
	})
}

func gitCommonDir(ctx context.Context, dir string) (string, error) {
	out, err := checkout.Git(ctx, dir, nil, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", gitReadError(err)
	}
	return out, nil
}

func branchCommits(ctx context.Context, sess state.Session, branch string, bases *repoBases) *int {
	if sess.Host != "" || branch == "" {
		return nil
	}
	dir := sessionDir(sess)
	base, err := bases.sessionBase(ctx, dir, sess)
	if err != nil {
		slog.Debug("session: base unknown, branch commits omitted", "session", sess.Name, "err", err)
		return nil
	}
	count, err := branchCommitsAhead(ctx, dir, base, gitLogLimit)
	if err != nil {
		slog.Debug("session: branch commits unreadable", "session", sess.Name, "err", err)
		return nil
	}
	return &count
}

func branchCommitsAhead(ctx context.Context, dir, base string, limit int) (int, error) {
	out, err := checkout.Git(ctx, dir, nil, "rev-list", "--max-count="+strconv.Itoa(limit), gitenv.EndOfOptions, base+"..HEAD")
	if err != nil {
		return 0, gitReadError(err)
	}
	if out == "" {
		return 0, nil
	}
	return len(strings.Split(out, "\n")), nil
}
