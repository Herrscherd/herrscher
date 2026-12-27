package host

import (
	"context"
	"log/slog"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/schedule"
	"github.com/Herrscherd/herrscher/core/internal/schedule/schedulecmd"
	"github.com/Herrscherd/herrscher/core/internal/schedule/scheduler"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

const schedulerTick = time.Minute

func schedulerSettings(messages *clitext.Messages) (func() time.Time, time.Duration, error) {
	clock, err := schedulerClock()
	if err != nil {
		return nil, 0, messages.CausedFailure(i18n.English, err, clitext.ServeSchedulerClock, nil)
	}
	tick, err := schedulerInterval()
	if err != nil {
		return nil, 0, messages.CausedFailure(i18n.English, err, clitext.ServeSchedulerTick, nil)
	}
	return clock, tick, nil
}

type schedulerSlot struct {
	sched *scheduler.Scheduler
}

func (s *schedulerSlot) fire(ctx context.Context, name string) error {
	if s.sched == nil {
		return &scheduler.NoDaemonError{Name: name}
	}
	return s.sched.Fire(ctx, name)
}

func mountScheduleFamily(reg *cli.Registry, messages *clitext.Messages, lang languageSource, store *state.State, agents agentLookup, slot *schedulerSlot) error {
	node, err := schedulecmd.Family(schedulecmd.Needs{
		Messages: messages,
		Lang:     lang,
		Desk: scheduler.NewDesk(scheduler.DeskNeeds{
			Book:         scheduleBook{State: store},
			Projects:     scheduleProjects{store: store},
			ActorOf:      store.ActorOfPrincipal,
			RequireAgent: func(name string) error { return requireScheduledAgent(agents, name) },
			SessionLive:  func(name string) bool { return liveSessionNamed(store, name) },
			Fire:         slot.fire,
		}),
		Now: func() (time.Time, error) { return currentScheduleTime(messages) },
	})
	if err != nil {
		return err
	}
	return reg.MountNative(node)
}

func currentScheduleTime(messages *clitext.Messages) (time.Time, error) {
	clock, err := schedulerClock()
	if err != nil {
		return time.Time{}, messages.CausedFailure(i18n.English, err, clitext.ServeSchedulerClock, nil)
	}
	return clock(), nil
}

func requireScheduledAgent(agents agentLookup, name string) error {
	if _, ok := agents.Get(name); !ok {
		return &agent.UnknownError{Name: name}
	}
	return nil
}

func liveSessionNamed(sessions sessionLister, name string) bool {
	rows := sessions.SnapshotSessions()
	for idx := range rows {
		if rows[idx].Name == name && !rows[idx].Archived {
			return true
		}
	}
	return false
}

type scheduleBook struct {
	*state.State
}

func (b scheduleBook) RemoveSchedule(name string, actor authz.Actor) (bool, error) {
	found, err := b.State.RemoveSchedule(name, actor)
	return found, projects.RoleFault(err)
}

func (b scheduleBook) SetSchedulePaused(name string, paused bool, actor authz.Actor) (bool, error) {
	found, err := b.State.SetSchedulePaused(name, paused, actor)
	return found, projects.RoleFault(err)
}

type scheduleProjects struct {
	store *state.State
}

func (p scheduleProjects) ProjectNamed(name string) (scheduler.Project, error) {
	project, ok := p.store.FindProject(name)
	if !ok {
		return scheduler.Project{}, &projects.NotFoundError{Name: name}
	}
	return scheduler.Project{Name: project.Name, ID: project.ID}, nil
}

func (p scheduleProjects) SessionProjectName(session string) string {
	return p.store.SessionProjectName(session)
}

func (p scheduleProjects) RequireProjectWriter(project string, actor authz.Actor) error {
	return projects.RoleFault(p.store.RequireProjectRole(project, actor, projects.RoleWrite))
}

type sessionOpener interface {
	Create(ctx context.Context, spec contracts.CreateSession) (contracts.Result, error)
}

type scheduleSessions struct {
	sessions sessionLister
	creator  sessionOpener
	seed     func(session, task string) bool
}

func (s scheduleSessions) Live(name string) bool {
	return liveSessionNamed(s.sessions, name)
}

func (s scheduleSessions) Open(ctx context.Context, name string, sched schedule.Schedule) error {
	_, err := s.creator.Create(WithLocalOperator(ctx), contracts.CreateSession{Name: name, Agent: sched.Agent, Project: sched.Project})
	return err
}

func (s scheduleSessions) Hand(session, task string) bool {
	return s.seed(session, task)
}

func newHostScheduler(store *state.State, creator sessionOpener, seed func(session, task string) bool, clock func() time.Time, tick time.Duration, log *slog.Logger) *scheduler.Scheduler {
	return scheduler.New(scheduler.Needs{
		Store:    store,
		Sessions: scheduleSessions{sessions: store, creator: creator, seed: seed},
		Now:      clock,
		Tick:     tick,
		Log:      log,
	})
}
