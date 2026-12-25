// Package scheduler keeps the schedules on behalf of the people who write them, and hands their task to a session when their window opens.
package scheduler

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/schedule"
)

// FireLimit bounds how long one firing may take to open its session and hand it the task.
const FireLimit = 5 * time.Minute

const (
	keySchedule = "schedule"
	keySession  = "session"
	keyErr      = "err"
)

// Store is where the scheduler reads the schedules and records their runs. RequireScheduleCreator refuses a schedule whose creator may no longer write the projects it reaches.
type Store interface {
	SnapshotSchedules() []schedule.Schedule
	StampScheduleRun(name, stampedAt string) error
	RequireScheduleCreator(sched schedule.Schedule) error
}

// Sessions is where the tasks go. Open creates the session called name for the agent of sched, and Hand reports whether a live session took the task.
type Sessions interface {
	Live(name string) bool
	Open(ctx context.Context, name string, sched schedule.Schedule) error
	Hand(session, task string) bool
}

// Needs is what the scheduler works with. Tick is how often it looks for open windows.
type Needs struct {
	Store    Store
	Sessions Sessions
	Now      func() time.Time
	Tick     time.Duration
	Log      *slog.Logger
}

// Scheduler fires each schedule when its window opens.
type Scheduler struct {
	needs Needs

	mu       sync.Mutex
	inflight map[string]bool
	wg       sync.WaitGroup
}

// New returns the scheduler that works with needs.
func New(needs Needs) *Scheduler {
	return &Scheduler{needs: needs, inflight: make(map[string]bool)}
}

// Run looks for open windows at each tick until ctx ends. Its first tick catches up on the windows missed while the daemon was down.
func (s *Scheduler) Run(ctx context.Context) {
	ticker := time.NewTicker(s.needs.Tick)
	defer ticker.Stop()
	caughtUp := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if !caughtUp {
				caughtUp = true
				s.catchUp(ctx)
				continue
			}
			s.tick(ctx)
		}
	}
}

func (s *Scheduler) claim(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.inflight[name] {
		return false
	}
	s.inflight[name] = true
	return true
}

func (s *Scheduler) release(name string) {
	s.mu.Lock()
	delete(s.inflight, name)
	s.mu.Unlock()
}

func (s *Scheduler) wait() { s.wg.Wait() }

func (s *Scheduler) tick(ctx context.Context) {
	now := s.needs.Now()
	due := dueCandidates(s.needs.Store.SnapshotSchedules(), now)
	if len(due) == 0 {
		return
	}
	fresh := s.needs.Store.SnapshotSchedules()
	for idx := range due {
		name := due[idx].Name
		if !s.claim(name) {
			continue
		}
		definition, found := named(fresh, name)
		if !found || !s.fireIfDue(ctx, definition, now) {
			s.release(name)
		}
	}
}

func dueCandidates(schedules []schedule.Schedule, now time.Time) []schedule.Schedule {
	var due []schedule.Schedule
	for idx := range schedules {
		if !schedules[idx].Paused && schedule.Due(schedules[idx], now) {
			due = append(due, schedules[idx])
		}
	}
	return due
}

func (s *Scheduler) fireIfDue(ctx context.Context, definition schedule.Schedule, now time.Time) bool {
	if definition.Paused || !schedule.Due(definition, now) {
		return false
	}
	if schedule.Stale(definition, now) {
		s.realign(definition, now)
		return false
	}
	s.launch(ctx, definition, "", stampFor(definition, now))
	return true
}

func stampFor(sc schedule.Schedule, now time.Time) time.Time {
	if w, ok := schedule.Window(sc, now); ok {
		return w
	}
	return now
}

func (s *Scheduler) realign(definition schedule.Schedule, now time.Time) {
	s.needs.Log.Warn("schedule: window passed longer ago than its grace, skipped",
		keySchedule, definition.Name, "grace", definition.Grace)
	if err := s.needs.Store.StampScheduleRun(definition.Name, stampOf(now)); err != nil {
		s.needs.Log.Warn("schedule: could not restart the cadence", keySchedule, definition.Name, keyErr, err)
	}
}

func (s *Scheduler) catchUp(ctx context.Context) {
	now := s.needs.Now()
	schedules := s.needs.Store.SnapshotSchedules()
	for idx := range schedules {
		definition := schedules[idx]
		if _, err := schedule.Next(definition, now); err != nil {
			s.needs.Log.Warn("schedule: unusable cadence, it will never fire", keySchedule, definition.Name, keyErr, err)
			continue
		}
		fire, late := schedule.CatchUp(definition, now)
		if !fire {
			continue
		}
		s.dispatch(ctx, definition, latePrefix(late), now.Add(-late))
	}
}

// Fire hands the task of the schedule called name to its session at once, whatever its cadence says, and leaves the cadence alone.
func (s *Scheduler) Fire(ctx context.Context, name string) error {
	definition, found := named(s.needs.Store.SnapshotSchedules(), name)
	if !found {
		return &schedule.NotFoundError{Name: name}
	}
	if !s.claim(name) {
		return &BusyError{Name: name}
	}
	defer s.release(name)
	fctx, cancel := context.WithTimeout(ctx, FireLimit)
	defer cancel()
	if !s.fire(fctx, definition, "") {
		return &NotTakenError{Name: name}
	}
	return nil
}

func (s *Scheduler) dispatch(ctx context.Context, definition schedule.Schedule, prefix string, when time.Time) {
	if !s.claim(definition.Name) {
		s.needs.Log.Debug("schedule: previous turn still in flight, skipping this window", keySchedule, definition.Name)
		return
	}
	s.launch(ctx, definition, prefix, when)
}

func (s *Scheduler) launch(ctx context.Context, definition schedule.Schedule, prefix string, when time.Time) {
	s.wg.Go(func() {
		defer s.release(definition.Name)
		fctx, cancel := context.WithTimeout(ctx, FireLimit)
		defer cancel()
		if !s.fire(fctx, definition, prefix) {
			return
		}
		if err := s.needs.Store.StampScheduleRun(definition.Name, stampOf(when)); err != nil {
			s.needs.Log.Warn("schedule: could not record the run", keySchedule, definition.Name, keyErr, err)
		}
	})
}

func (s *Scheduler) fire(ctx context.Context, definition schedule.Schedule, prefix string) bool {
	if err := s.needs.Store.RequireScheduleCreator(definition); err != nil {
		s.needs.Log.Warn("schedule: its creator no longer writes the project, not firing", keySchedule, definition.Name, keyErr, err)
		return false
	}
	name, ok := s.target(ctx, definition)
	if !ok {
		return false
	}
	if !s.needs.Sessions.Hand(name, prefix+definition.Task) {
		s.needs.Log.Warn("schedule: no live session to hand the task to", keySchedule, definition.Name, keySession, name)
		return false
	}
	return true
}

func (s *Scheduler) target(ctx context.Context, definition schedule.Schedule) (string, bool) {
	if definition.Session != "" {
		if s.needs.Sessions.Live(definition.Session) {
			return definition.Session, true
		}
		s.needs.Log.Warn("schedule: the target session is not there", keySchedule, definition.Name, keySession, definition.Session)
		return "", false
	}
	want := schedule.SessionName(definition)
	if s.needs.Sessions.Live(want) {
		return want, true
	}
	if err := s.needs.Sessions.Open(ctx, want, definition); err != nil {
		s.needs.Log.Warn("schedule: could not open the session", keySchedule, definition.Name, keySession, want, keyErr, err)
		return "", false
	}
	return want, true
}

func latePrefix(late time.Duration) string {
	if late <= 0 {
		return ""
	}
	return fmt.Sprintf("[This scheduled turn is %s late: its window passed while the daemon was down.]\n\n", late.Round(time.Minute))
}
