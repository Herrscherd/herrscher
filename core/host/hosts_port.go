package host

import (
	"github.com/Herrscherd/herrscher/core/agentlaunch"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/runner"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/hostview"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
)

func newHostPlacer(messages *clitext.Messages, store *state.State, placement *fleet.Placement, instanceID string, local *worktree.Worktreer, workspaces agent.Workspaces) hostview.Placer {
	return hostview.Placer{
		Store:     store,
		Placement: placement,
		Local:     local,
		Remote: func(transport runner.SSH, bin string) *worktree.Remote {
			return worktree.NewRemote(messages, transport, bin, instanceID)
		},
		Workspaces: workspaces,
		Profiles:   agentlaunch.LocalProfiles(messages),
	}
}
