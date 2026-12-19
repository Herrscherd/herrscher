package worktree

import (
	"context"
	"path/filepath"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/redact"
)

// AttachBranch adds a worktree at name under the sessions root of repo, checking out the existing local branch, with no session behind it.
func (w *Worktreer) AttachBranch(ctx context.Context, repo, name, branch string) (Checkout, error) {
	if err := ctx.Err(); err != nil {
		return Checkout{}, err
	}
	path := filepath.Join(SessionsRoot(repo, w.instanceID), name)
	out, err := gitenv.Command(ctx, subWorktreeArgs(repo, attachWorktreeArgs(path, branch))...).CombinedOutput()
	if err != nil {
		return Checkout{}, NewFailure(w.messages, clitext.WorktreeAddFailed, clitext.Params{clitext.ParamOutput: redact.Output(out)}, err)
	}
	return Checkout{Path: path}, nil
}
