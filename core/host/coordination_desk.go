package host

import (
	"context"
	"io"
	"log/slog"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/approval"
	"github.com/Herrscherd/herrscher/core/internal/manager"
	"github.com/Herrscherd/herrscher/core/internal/session/coordination"
	"github.com/Herrscherd/herrscher/core/internal/session/coordination/coordinationcmd"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/worktree"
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

func (s *coordinatorSlot) seedForwarder(layout RuntimeLayout) seedCommandForwarder {
	if s.coord != nil {
		return nil
	}
	return forwarderFor(layout)
}

func wireCoordination(hubCore *hub, deps hostDeps, store *state.State, sessions *sessionTable) *coordination.Coordinator {
	coord := coordination.New(coordination.Needs{
		Messages:  hubCore.messages,
		Sessions:  coordinatedSessions{recorded: store, lifecycle: hubCore, setDone: store.SetTaskDone},
		Agents:    coordinatedAgents{agents: deps.agents, messages: hubCore.messages},
		Worktrees: coordinatedWorktrees{deps.wt},
		Postures: workerPostures{
			standing: func() string { return store.ExecutionDefaults().Mode },
			set:      postureSetter(store, deps.handler.HookApprovals),
		},
		Inbox: sessions,
	})
	hubCore.coordinator = coord
	deps.seedCoord.coord = coord
	return coord
}

func coordinationCommands(name func(string) contracts.Name, lang languageSource, store sessionFinder, sessions *sessionTable, warnings io.Writer, seedCoord *coordinatorSlot) []contracts.Command {
	messages := sessions.messages
	language := languageOfSessions(store, lang)
	return coordinationcmd.Commands(name, coordinationcmd.Needs{
		Messages:    messages,
		Coordinator: seedCoord.commanded,
		Language:    language,
		Publish:     sessions.notices.emit,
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

type coordinatedLifecycle interface {
	CreateCoordinated(ctx context.Context, spec contracts.CreateSession, vendor, model string) (contracts.Result, error)
	Close(ctx context.Context, name string, force bool) (contracts.Result, error)
}

type coordinatedSessions struct {
	recorded  sessionLister
	lifecycle coordinatedLifecycle
	setDone   func(name string, done bool) error
}

func (s coordinatedSessions) MarkDone(name string) {
	if err := s.setDone(name, true); err != nil {
		slog.Warn("task done mark not saved", "session", name, "err", err)
	}
}

func (s coordinatedSessions) All() []coordination.Session {
	recorded := s.recorded.SnapshotSessions()
	sessions := make([]coordination.Session, len(recorded))
	for idx := range recorded {
		sessions[idx] = coordination.Session{
			Name:        recorded[idx].Name,
			Incarnation: recorded[idx].Incarnation,
			Parent:      recorded[idx].Parent,
			Project:     recorded[idx].Project,
			Vendor:      recorded[idx].Vendor,
			Cmd:         recorded[idx].Cmd,
			Worktree:    recorded[idx].Worktree,
			Approvals:   recorded[idx].Approvals,
			Language:    sessionLanguage(recorded[idx], i18n.French),
		}
	}
	return sessions
}

func (s coordinatedSessions) Create(ctx context.Context, worker coordination.Worker) error {
	if contracts.PrincipalFrom(ctx) == "" {
		ctx = WithLocalOperator(ctx)
	}
	_, err := s.lifecycle.CreateCoordinated(ctx, contracts.CreateSession{
		Name:    worker.Name,
		Project: worker.Project,
		Cmd:     worker.Cmd,
		Agent:   worker.Agent,
		Base:    worker.Base,
		Parent:  worker.Parent,
	}, worker.Vendor, worker.Model)
	return err
}

func (s coordinatedSessions) Abandon(ctx context.Context, name string) error {
	_, err := s.lifecycle.Close(ctx, name, true)
	return err
}

type coordinatedAgents struct {
	agents   agentLookup
	messages *clitext.Messages
}

func (a coordinatedAgents) Get(name string) (coordination.Agent, bool) {
	found, ok := a.agents.Get(name)
	if !ok {
		return coordination.Agent{}, false
	}
	return a.coordinated(&found), true
}

func (a coordinatedAgents) List() ([]coordination.Agent, error) {
	listed, err := a.agents.List()
	if err != nil {
		return nil, err
	}
	agents := make([]coordination.Agent, len(listed))
	for idx := range listed {
		agents[idx] = a.coordinated(&listed[idx])
	}
	return agents, nil
}

func (a coordinatedAgents) coordinated(read *agent.Agent) coordination.Agent {
	coordinated := coordination.Agent{Name: read.Name, Backend: read.Backend, Cmd: read.Cmd, Tags: read.Tags, Roles: read.WorkerModels}
	if read.WorkerModelsErr != nil {
		coordinated.RolesErr = &workerModelsError{messages: a.messages, Agent: read.Name, Cause: read.WorkerModelsErr}
	}
	return coordinated
}

type coordinatedWorktrees struct {
	worktrees *worktree.Worktreer
}

func (w coordinatedWorktrees) IsClean(ctx context.Context, path string) (bool, error) {
	return w.worktrees.IsCleanAt(ctx, path)
}

func (w coordinatedWorktrees) Branch(session string) string {
	return w.worktrees.Branch(session)
}

func (w coordinatedWorktrees) BranchExists(ctx context.Context, path, branch string) (bool, error) {
	return w.worktrees.BranchExistsAt(ctx, path, branch)
}

func (w coordinatedWorktrees) SessionBranch(ctx context.Context, path string) (string, error) {
	return worktree.SessionBranch(ctx, w.worktrees, path)
}

func (w coordinatedWorktrees) Merge(ctx context.Context, leadPath, branch string) (coordination.Merge, error) {
	outcome, conflicts, err := w.worktrees.MergeInto(ctx, leadPath, branch)
	if err != nil {
		return coordination.Merge{}, err
	}
	switch outcome {
	case worktree.MergeConflict:
		return coordination.Merge{Outcome: coordination.MergeConflict, Conflicts: conflicts}, nil
	case worktree.MergeUpToDate:
		return coordination.Merge{Outcome: coordination.MergeUpToDate}, nil
	case worktree.MergeApplied:
	}
	return coordination.Merge{Outcome: coordination.MergeApplied}, nil
}

type workerPostures struct {
	standing func() string
	set      func(ctx context.Context, worker, mode string) error
}

func (p workerPostures) Grant(leadMode, requested string) (string, error) {
	return approval.NewDelegation(leadMode, p.standing()).Grant(requested)
}

func (p workerPostures) Allow(leadMode, granted string) error {
	return approval.NewDelegation(leadMode, p.standing()).Allow(granted)
}

func (workerPostures) Check(worker, vendor, mode string) error {
	return manager.CheckWorkerMode(GateFor, worker, vendor, mode)
}

func (p workerPostures) Set(ctx context.Context, worker, mode string) error {
	return p.set(ctx, worker, mode)
}

type coordinationReader struct {
	coordinator *coordination.Coordinator
}

func (r coordinationReader) CoordinationView(name string) (manager.CoordView, bool) {
	view, ok := r.coordinator.View(name)
	if !ok {
		return manager.CoordView{}, false
	}
	return manager.CoordView{
		Role: view.Role, Lead: view.Lead, Reported: view.Reported,
		Expected: view.Expected, Complete: view.Complete,
	}, true
}
