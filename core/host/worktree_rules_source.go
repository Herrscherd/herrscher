package host

import (
	"context"

	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/worktreerules"
)

type worktreeRules struct {
	projects *projects.Projects
}

func (r worktreeRules) Rules(ctx context.Context, name string) (worktreerules.Rules, error) {
	found, err := r.projects.Show(ctx, name)
	return found.Worktree, err
}

func (r worktreeRules) SetWorktreeRules(ctx context.Context, name string, update worktreerules.Update) (worktreerules.Rules, error) {
	changed, err := r.projects.SetWorktreeRules(ctx, name, update)
	return changed.Worktree, err
}
