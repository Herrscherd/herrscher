package sessiongit

import (
	"context"
	"log/slog"
	"strconv"
	"strings"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
)

// BranchCounter counts the commits of the branches of several sessions and resolves the base of each repository only once. One goroutine at a time may use it.
type BranchCounter struct {
	log   *slog.Logger
	bases map[string]resolvedBase
}

type resolvedBase struct {
	base string
	err  error
}

// NewBranchCounter returns a counter that writes to log what it could not count.
func NewBranchCounter(log *slog.Logger) *BranchCounter {
	return &BranchCounter{log: log, bases: make(map[string]resolvedBase)}
}

// Commits returns how many commits branch has over the base of session, up to the most a Status lists, or nil when they cannot be counted.
func (c *BranchCounter) Commits(ctx context.Context, session Session, branch string) *int {
	if session.Remote || branch == "" {
		return nil
	}
	base, err := c.base(ctx, session)
	if err != nil {
		c.log.Debug("session: base unknown, branch commits omitted", "session", session.Name, "err", err)
		return nil
	}
	count, err := commitsAhead(ctx, session.Dir, base)
	if err != nil {
		c.log.Debug("session: branch commits unreadable", "session", session.Name, "err", err)
		return nil
	}
	return &count
}

func (c *BranchCounter) base(ctx context.Context, session Session) (string, error) {
	return session.baseWith(func() (string, error) {
		repository, err := sessiondiff.CommonDir(ctx, session.Dir)
		if err != nil {
			return "", err
		}
		known, ok := c.bases[repository]
		if !ok {
			base, err := sessiondiff.ResolveBase(ctx, session.Dir)
			known = resolvedBase{base: base, err: err}
			c.bases[repository] = known
		}
		return known.base, known.err
	})
}

func commitsAhead(ctx context.Context, dir, base string) (int, error) {
	out, err := checkout.Git(ctx, dir, nil, "rev-list", "--max-count="+strconv.Itoa(logLimit), gitenv.EndOfOptions, base+"..HEAD")
	if err != nil {
		return 0, failure(ErrRead, err)
	}
	if out == "" {
		return 0, nil
	}
	return len(strings.Split(out, "\n")), nil
}
