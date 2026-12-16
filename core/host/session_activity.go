package host

import (
	"context"
	"log/slog"
	"strconv"
	"strings"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func messageCount(folds *transcripts.Cache, path string) *int {
	tally := folds.Tally(path)
	if tally.Entries == 0 {
		return nil
	}
	count := tally.Messages
	return &count
}

func branchCommits(ctx context.Context, sess state.Session, branch string) *int {
	if sess.Host != "" || branch == "" {
		return nil
	}
	dir := sessionDir(sess)
	base, err := sessionGitBase(ctx, dir, sess)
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
	out, err := prGit(ctx, dir, nil, "rev-list", "--max-count="+strconv.Itoa(limit), gitenv.EndOfOptions, base+"..HEAD")
	if err != nil {
		return 0, gitReadError(err)
	}
	if out == "" {
		return 0, nil
	}
	return len(strings.Split(out, "\n")), nil
}
