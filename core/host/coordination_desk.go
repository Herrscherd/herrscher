package host

import (
	"context"
	"io"
	"log/slog"

	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/errortext"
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

func newCoordinator(sessionsOf *hub, cohorts *coordination.Cohorts, deps *hostEngines, store *state.State, sessions *sessionTable, log *slog.Logger) *coordination.Coordinator {
	modes := postureview.Modes{Store: store, Gates: ungatedBackend}
	return coordination.New(coordination.Needs{
		Messages:  sessionsOf.messages,
		Sessions:  coordinationview.Sessions{Recorded: store, Lifecycle: sessionsOf, SetDone: store.SetTaskDone},
		Agents:    coordinationview.Agents{Roster: deps.agents, Gate: agent.Gate{Profiles: deps.agents, Belongs: memberOf(store), Log: log}},
		Worktrees: coordinationview.Worktrees{Worktreer: deps.wt},
		Postures: coordinationview.Postures{
			Gates:    ungatedBackend,
			Standing: func() string { return store.ExecutionDefaults().Mode },
			Assign: func(ctx context.Context, worker, mode string) error {
				return modes.SetWorker(ctx, worker, mode, deps.lifecycle.HookApprovals)
			},
		},
		Inbox:   sessions,
		Cohorts: cohorts,
	})
}

func coordinationCommands(name func(string) command.Name, lang languageSource, store sessionFinder, sessions *sessionTable, warnings io.Writer, coordinator func() (coordinationcmd.Coordinator, error)) []command.Command {
	messages := sessions.messages
	language := languageOfSessions(store, lang)
	return coordinationcmd.Commands(name, coordinationcmd.Needs{
		Messages:    messages,
		Coordinator: coordinator,
		Language:    language,
		Publish:     sessions.notices.Publish,
		WarnRefused: func(session, refusal string, cause error) {
			spoken := language(session)
			warnToCaused(messages, warnings, spoken, errortext.Localize(messages, spoken, cause), clitext.WarnCoordinationRefused, clitext.Params{
				clitext.ParamName:    session,
				clitext.ParamRefusal: refusal,
			})
		},
		CheckApprovals: approval.CheckMode,
		SpawnLimit:     sessionSpawnLimit,
		AnswerLimit:    sessionMergeLimit,
	})
}
