package host

import (
	"context"
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
	"github.com/Herrscherd/herrscher/core/internal/session/coordination"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/coordinationview"
)

type fakeSessions struct{ list []state.Session }

func (f fakeSessions) SnapshotSessions() []state.Session { return f.list }

type fakeAgents struct {
	known    map[string]bool
	profiles map[string]agent.Agent
	roster   []agent.Agent
}

func (f fakeAgents) Get(name string) (agent.Agent, bool) {
	if found, ok := f.profiles[name]; ok {
		return found, true
	}
	return agent.Agent{}, f.known[name]
}

func (f fakeAgents) List() ([]agent.Agent, error) { return f.roster, nil }

type fakeLifecycle struct {
	spec          gateway.CreateSession
	vendor, model string
	created       int
	refuseAt      int
	createErr     error
	closed        []string
	closeErr      error
}

func (f *fakeLifecycle) CreateCoordinated(_ context.Context, spec gateway.CreateSession, vendor, model string) (contracts.Result, error) {
	f.created++
	if f.created == f.refuseAt {
		return contracts.Result{}, f.createErr
	}
	f.spec, f.vendor, f.model = spec, vendor, model
	return contracts.Result{}, nil
}

func (f *fakeLifecycle) Close(_ context.Context, name string, _ bool) (contracts.Result, error) {
	f.closed = append(f.closed, name)
	return contracts.Result{}, f.closeErr
}

type fakeBranches struct{}

func (fakeBranches) Branch(name string) string { return "session/" + name }

func (fakeBranches) BranchAt(_ context.Context, path string) (string, error) {
	return "session/" + path[len("/wt/"):], nil
}

type fakeWorktrees struct{ fakeBranches }

func (fakeWorktrees) IsClean(context.Context, string) (bool, error) { return true, nil }

func (fakeWorktrees) BranchExists(context.Context, string, string) (bool, error) { return false, nil }

func (w fakeWorktrees) SessionBranch(ctx context.Context, path string) (string, error) {
	return w.BranchAt(ctx, path)
}

func (fakeWorktrees) Merge(context.Context, string, string) (coordination.Merge, error) {
	return coordination.Merge{Outcome: coordination.MergeApplied}, nil
}

type workerJournal struct {
	events     []string
	postureErr error
	doneErr    error
}

func (j *workerJournal) SeedAttempt(session, text string, _ backlog.Handoff) bool {
	j.events = append(j.events, "seed:"+session+"|"+text)
	return true
}

func (*workerJournal) RefuseSeed(string, string, backlog.Handoff) {}

func (j *workerJournal) setDone(session string, done bool) error {
	j.events = append(j.events, fmt.Sprintf("done:%s:%t", session, done))
	return j.doneErr
}

func (j *workerJournal) setPosture(_ context.Context, worker, mode string) error {
	j.events = append(j.events, "posture:"+worker+":"+mode)
	return j.postureErr
}

type coordinationWorld struct {
	sessions  []state.Session
	agents    fakeAgents
	lifecycle coordinationview.Lifecycle
	worktrees coordination.Worktrees
	journal   *workerJournal
	inbox     coordination.Inbox
	cohorts   *coordination.Cohorts
}

func newCoordinationWorld(lifecycle coordinationview.Lifecycle, sessions ...state.Session) *coordinationWorld {
	journal := &workerJournal{}
	return &coordinationWorld{
		sessions:  sessions,
		cohorts:   coordination.NewCohorts(),
		agents:    fakeAgents{known: map[string]bool{"scripter": true}},
		lifecycle: lifecycle,
		worktrees: fakeWorktrees{},
		journal:   journal,
		inbox:     journal,
	}
}

func (w *coordinationWorld) hire(agents ...agent.Agent) {
	w.agents = fakeAgents{profiles: make(map[string]agent.Agent, len(agents)), roster: agents}
	for idx := range agents {
		w.agents.profiles[agents[idx].Name] = agents[idx]
	}
}

func (w *coordinationWorld) coordinator() *coordination.Coordinator {
	return coordination.New(coordination.Needs{
		Messages:  clitext.NewMessages(),
		Sessions:  coordinationview.Sessions{Recorded: fakeSessions{list: w.sessions}, Lifecycle: w.lifecycle, SetDone: w.journal.setDone},
		Agents:    coordinationview.Agents{Roster: w.agents},
		Worktrees: w.worktrees,
		Postures:  coordinationview.Postures{Gates: ungatedBackend, Standing: func() string { return "bypass" }, Assign: w.journal.setPosture},
		Inbox:     w.inbox,
		Cohorts:   w.cohorts,
	})
}

func leadSession() state.Session {
	return state.Session{Name: "lead", Project: "proj", Worktree: "/wt/lead", Vendor: "banyan"}
}
