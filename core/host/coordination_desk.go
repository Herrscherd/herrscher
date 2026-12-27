package host

import (
	"context"
	"io"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/session/coordination"
	"github.com/Herrscherd/herrscher/core/internal/session/coordination/coordinationcmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/coordinationview"
	"github.com/Herrscherd/herrscher/core/internal/state/postureview"
	"github.com/Herrscherd/herrscher/core/localized"
)

var errCoordinationNoCoordinator = localized.NewSentinel(clitext.HostFaultCoordinationNoCoordinator, "no coordinator is wired on this host")

type sessionLister interface {
	SnapshotSessions() []state.Session
}

type agentLookup interface {
	Get(name string) (agent.Agent, bool)
	List() ([]agent.Agent, error)
}

type coordinatorSlot struct {
	coord *coordination.Coordinator
}

func (s *coordinatorSlot) commanded() (coordinationcmd.Coordinator, error) {
	if s.coord == nil {
		return nil, errCoordinationNoCoordinator
	}
	return s.coord, nil
}

func (s *coordinatorSlot) view(session string) (coordination.View, bool) {
	if s.coord == nil {
		return coordination.View{}, false
	}
	return s.coord.View(session)
}

func (s *coordinatorSlot) seedForwarder(layout RuntimeLayout) seedCommandForwarder {
	if s.coord != nil {
		return nil
	}
	return forwarderFor(layout)
}

func wireCoordination(hubCore *hub, deps hostDeps, store *state.State, sessions *sessionTable) {
	modes := postureview.Modes{Store: store, Gates: ungatedBackend}
	coord := coordination.New(coordination.Needs{
		Messages:  hubCore.messages,
		Sessions:  coordinationview.Sessions{Recorded: store, Lifecycle: hubCore, SetDone: store.SetTaskDone},
		Agents:    coordinationview.Agents{Roster: deps.agents},
		Worktrees: coordinationview.Worktrees{Worktreer: deps.wt},
		Postures: coordinationview.Postures{
			Gates:    ungatedBackend,
			Standing: func() string { return store.ExecutionDefaults().Mode },
			Assign: func(ctx context.Context, worker, mode string) error {
				return modes.SetWorker(ctx, worker, mode, deps.lifecycle.HookApprovals)
			},
		},
		Inbox: sessions,
	})
	hubCore.coordinator = coord
	deps.seedCoord.coord = coord
}

func coordinationCommands(name func(string) contracts.Name, lang languageSource, store sessionFinder, sessions *sessionTable, warnings io.Writer, seedCoord *coordinatorSlot) []contracts.Command {
	messages := sessions.messages
	language := languageOfSessions(store, lang)
	return coordinationcmd.Commands(name, coordinationcmd.Needs{
		Messages:    messages,
		Coordinator: seedCoord.commanded,
		Language:    language,
		Publish:     sessions.notices.Publish,
		WarnRefused: func(session, refusal string, cause error) {
			spoken := language(session)
			warnToCaused(messages, warnings, spoken, LocalizeError(messages, spoken, cause), clitext.WarnCoordinationRefused, clitext.Params{
				clitext.ParamName:    session,
				clitext.ParamRefusal: refusal,
			})
		},
		CheckApprovals: approval.CheckMode,
		SpawnLimit:     sessionSpawnLimit,
		AnswerLimit:    sessionMergeLimit,
	})
}
