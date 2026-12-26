package host

import (
	"io"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/provision"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/provisionview"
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
	chooser := testChooser(options, st, agents)
	folders := sessionFolders{desk: provision.New(provision.Needs{
		Agents:   agents,
		Sessions: provisionview.Sessions{Store: st, Vendors: chooser, Gated: approval.Gates(ungatedBackend).Gated},
		Messages: clitext.NewMessages(),
		Log:      discardLogger(),
	})}
	placer := placerOver(st, newPlacement(st, fleet.Dialer{}, unknownVersion))
	places := newWorkplaces(workplaceAssembly{
		messages: clitext.NewMessages(),
		store:    st,
		hosts:    stoppingHosts{placer},
		lang:     fixedLanguage(i18n.English),
		warnings: io.Discard,
	})
	return newManagerHandler(clitext.NewMessages(), channelAdmins{}.desk(clitext.NewMessages()), options, partDir, st, sup, places, placer, agents, chooser, folders, transcripts.NewCache(discardLogger()))
}
