package host

import (
	"io"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/agent/provision"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/fleet"
	"github.com/Herrscherd/herrscher/core/internal/session/launch"
	"github.com/Herrscherd/herrscher/core/internal/session/sessioncmd"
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

func livingOver(t *testing.T, options Options, partDir string, st *state.State, sup *supervisor.Supervisor, agents *agent.Store) sessioncmd.LifecycleNeeds {
	t.Helper()
	return livingWith(t, newSessionTable(clitext.NewMessages(), nil, nil), options, partDir, st, sup, agents)
}

func livingWith(t *testing.T, sessions *sessionTable, options Options, partDir string, st *state.State, sup *supervisor.Supervisor, agents *agent.Store) sessioncmd.LifecycleNeeds {
	t.Helper()
	options = withOperatorLanguage(options)
	options.StatePath = filepath.Join(partDir, "state.json")
	chooser := testChooser(options, st, agents)
	folders := provision.New(provision.Needs{
		Agents:   agents,
		Sessions: provisionview.Sessions{Store: st, Vendors: chooser, Gated: approval.Gates(ungatedBackend).Gated},
		Messages: clitext.NewMessages(),
		Log:      discardLogger(),
	})
	placer := placerOver(st, newPlacement(st, fleet.Dialer{}, unknownVersion))
	places := newWorkplaces(workplaceAssembly{
		messages: clitext.NewMessages(),
		store:    st,
		hosts:    stoppingHosts{placer},
		lang:     fixedLanguage(i18n.English),
		warnings: io.Discard,
	})
	desk := newLifecycleDesk(t.Context(), lifecycleAssembly{
		messages:   clitext.NewMessages(),
		options:    options,
		store:      st,
		sessions:   sessions,
		supervisor: sup,
		hosts:      placer,
		agents:     agents,
		folders:    folders,
		folds:      transcripts.NewCache(discardLogger()),
		forge:      newForgeDesk(sessions, options, st, &coordinatorSlot{}),
		homes:      channelAdmins{}.desk(clitext.NewMessages()),
		places:     places,
		launches:   chooser,
		notices:    newGatewayNotices(nil, sessions.notices),
	})
	return newLifecycleNeeds(clitext.NewMessages(), options.live.Get, desk)
}
