package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/supervisor"
	"github.com/Herrscherd/herrscher/core/internal/transcripts"
)

func testChooser(options Options, st *state.State, agents *agent.Store) *launch.Chooser {
	return newLaunchChooser(launchAssembly{
		messages:       clitext.NewMessages(),
		store:          st,
		agents:         agents,
		placer:         placerOver(st, newPlacement(st, fleet.Dialer{}, unknownVersion)),
		backendEnabled: options.backendEnabled(),
		defaultCmd:     options.DefaultCmd,
	})
}

func handlerOver(t *testing.T, options Options, partDir string, st *state.State, sup *supervisor.Supervisor, agents *agent.Store) *manager.Handler {
	t.Helper()
	return newManagerHandler(clitext.NewMessages(), channelAdmins{}.desk(clitext.NewMessages()), options, partDir, st, sup, stoppingWorktrees{}, agents, testChooser(options, st, agents), nil, transcripts.NewCache(discardLogger()))
}
