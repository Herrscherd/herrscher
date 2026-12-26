package worktree

import (
	"context"

	"github.com/Herrscherd/herrscher/core/localized"
)

// ErrResumeRemote reports a take-over of a worktree on another host, which is not served yet.
var ErrResumeRemote = localized.CauseError("a worktree on another host cannot be taken over yet")

// Resume returns the worktree at path, a worktree of a session of repo that git reads, as the checkout a new session takes over.
func (w *Worktreer) Resume(ctx context.Context, repo, path string) (Checkout, error) {
	if err := ctx.Err(); err != nil {
		return Checkout{}, err
	}
	if _, ok := recordedChild(w.sessionsRoot(repo), path); !ok || isSymlink(path) {
		return Checkout{}, refuse(RefusedWorktreePath, path)
	}
	registered, err := w.registeredWorktree(ctx, repo, path)
	if err != nil {
		return Checkout{}, err
	}
	if !registered {
		return Checkout{}, refuse(RefusedWorktreePath, path)
	}
	condition, err := conditionOf(ctx, path)
	if err != nil {
		return Checkout{}, err
	}
	if condition == Missing {
		return Checkout{}, refuse(RefusedWorktreePath, path)
	}
	if condition == Broken {
		return Checkout{}, refuse(RefusedBrokenWorktree, path)
	}
	return Checkout{Path: path}, nil
}

// Resume refuses a worktree on another host, which cannot be taken over yet.
func (r *Remote) Resume(context.Context, string, string) (Checkout, error) {
	return Checkout{}, ErrResumeRemote
}
