package host

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/issuetrigger"
	"github.com/Herrscherd/herrscher/core/internal/schedule"
)

const (
	schedulerTick = time.Minute
	fireTimeout   = 5 * time.Minute
)

type scheduleStore interface {
	SnapshotSchedules() []schedule.Schedule
	StampScheduleRun(name, at string) error
	RemoveSchedule(name string) (bool, error)
}

type scheduleCreator interface {
	Create(context.Context, contracts.CreateSession) (contracts.Result, error)
}

type scheduleRunner interface {
	fireNow(ctx context.Context, name string) error
}

type issuePoller interface {
	Poll(ctx context.Context, target issuetrigger.Target) error
}

type scheduler struct {
	store    scheduleStore
	sessions sessionLister
	creator  scheduleCreator
	seed     func(session, task string) bool
	now      func() time.Time
	interval time.Duration

	issues       issuePoller
	issueTargets []issuetrigger.Target

	mu        sync.Mutex
	inflight  map[string]bool
	issueLast map[string]time.Time
	wg        sync.WaitGroup
}

func newScheduler(store scheduleStore, sessions sessionLister, creator scheduleCreator,
	seed func(string, string) bool, now func() time.Time, interval time.Duration,
) *scheduler {
	return &scheduler{
		store:    store,
		sessions: sessions,
		creator:  creator,
		seed:     seed,
		now:      now,
		interval: interval,
		inflight: make(map[string]bool),
	}
}

func (s *scheduler) withIssues(poller issuePoller, targets []issuetrigger.Target) *scheduler {
	s.issues = poller
	s.issueTargets = targets
	s.issueLast = make(map[string]time.Time)
	return s
}

func (s *scheduler) Run(ctx context.Context) {
	ticker := time.NewTicker(s.interval)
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

func (s *scheduler) claim(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.inflight[name] {
		return false
	}
	s.inflight[name] = true
	return true
}

func (s *scheduler) release(name string) {
	s.mu.Lock()
	delete(s.inflight, name)
	s.mu.Unlock()
}

func (s *scheduler) wait() { s.wg.Wait() }

func (s *scheduler) tick(ctx context.Context) {
	now := s.now()
	s.pollIssues(ctx, now)
	due := dueCandidates(s.store.SnapshotSchedules(), now)
	if len(due) == 0 {
		return
	}
	fresh := s.store.SnapshotSchedules()
	for idx := range due {
		name := due[idx].Name
		if !s.claim(name) {
			continue
		}
		definition, found := findSchedule(fresh, name)
		if !found || !s.fireIfDue(ctx, definition, now) {
			s.release(name)
		}
	}
}

func (s *scheduler) pollIssues(ctx context.Context, now time.Time) {
	for idx := range s.issueTargets {
		target := s.issueTargets[idx]
		key := "issues:" + target.Repo.String()
		if !s.beginIssuePoll(key, target.Period, now) {
			continue
		}
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			defer s.release(key)
			fctx, cancel := context.WithTimeout(ctx, fireTimeout)
			defer cancel()
			if err := s.issues.Poll(fctx, target); err != nil {
				slog.Warn("issue trigger: read failed, retrying on the next tick", "repo", target.Repo.String(), "err", err)
				s.forgetIssuePoll(key)
			}
		}()
	}
}

func (s *scheduler) beginIssuePoll(key string, period time.Duration, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.inflight[key] {
		return false
	}
	if last, polled := s.issueLast[key]; polled && now.Sub(last) < period {
		return false
	}
	s.inflight[key] = true
	s.issueLast[key] = now
	return true
}

func (s *scheduler) forgetIssuePoll(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.issueLast, key)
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

func (s *scheduler) fireIfDue(ctx context.Context, definition schedule.Schedule, now time.Time) bool {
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

func findSchedule(schedules []schedule.Schedule, name string) (schedule.Schedule, bool) {
	for idx := range schedules {
		if schedules[idx].Name == name {
			return schedules[idx], true
		}
	}
	return schedule.Schedule{}, false
}

func schedulerSettings(messages *hostMessages) (func() time.Time, time.Duration, error) {
	clock, err := schedulerClock()
	if err != nil {
		return nil, 0, wrapHost(messages, err, "serve.scheduler_clock", map[string]any{detailParam: err.Error()})
	}
	tick, err := schedulerInterval()
	if err != nil {
		return nil, 0, wrapHost(messages, err, "serve.scheduler_tick", map[string]any{detailParam: err.Error()})
	}
	return clock, tick, nil
}

func stampFor(sc schedule.Schedule, now time.Time) time.Time {
	if w, ok := schedule.Window(sc, now); ok {
		return w
	}
	return now
}

func (s *scheduler) realign(definition schedule.Schedule, now time.Time) {
	slog.Warn("schedule: window passed longer ago than its grace, skipped",
		keySchedule, definition.Name, "grace", definition.Grace)
	s.settle(definition, now)
}

func (s *scheduler) retireOneShot(definition schedule.Schedule) bool {
	removed, err := s.store.RemoveSchedule(definition.Name)
	if err != nil {
		slog.Warn("schedule: could not retire the one-shot, it is not delivered", keySchedule, definition.Name, "err", err)
		return false
	}
	if !removed {
		slog.Warn("schedule: the one-shot is already retired, it is not delivered", keySchedule, definition.Name)
	}
	return removed
}

func (s *scheduler) settle(definition schedule.Schedule, when time.Time) {
	if definition.At != "" {
		s.retireOneShot(definition)
		return
	}
	if err := s.store.StampScheduleRun(definition.Name, when.UTC().Format(time.RFC3339)); err != nil {
		slog.Warn("schedule: could not restart the cadence", keySchedule, definition.Name, "err", err)
	}
}

func (s *scheduler) catchUp(ctx context.Context) {
	now := s.now()
	schedules := s.store.SnapshotSchedules()
	for idx := range schedules {
		definition := schedules[idx]
		if _, err := schedule.NextWindow(definition); err != nil {
			slog.Warn("schedule: unusable cadence, it will never fire", keySchedule, definition.Name, "err", err)
			continue
		}
		fire, late := schedule.CatchUp(definition, now)
		if !fire {
			continue
		}
		s.dispatch(ctx, definition, latePrefix(late), now.Add(-late))
	}
}

func (s *scheduler) fireNow(ctx context.Context, name string) error {
	schedules := s.store.SnapshotSchedules()
	for idx := range schedules {
		definition := schedules[idx]
		if definition.Name != name {
			continue
		}
		return s.fireScheduled(ctx, definition)
	}
	return &NotFoundError{Kind: kindSchedule, Name: name}
}

func (s *scheduler) fireScheduled(ctx context.Context, definition schedule.Schedule) error {
	if !s.claim(definition.Name) {
		return &scheduleBusyError{Name: definition.Name}
	}
	defer s.release(definition.Name)
	fctx, cancel := context.WithTimeout(ctx, fireTimeout)
	defer cancel()
	if !s.fire(fctx, definition, "") {
		return &taskNotTakenError{Schedule: definition.Name}
	}
	return nil
}

func (s *scheduler) dispatch(ctx context.Context, definition schedule.Schedule, prefix string, when time.Time) {
	if !s.claim(definition.Name) {
		slog.Debug("schedule: previous turn still in flight, skipping this window", keySchedule, definition.Name)
		return
	}
	s.launch(ctx, definition, prefix, when)
}

func (s *scheduler) launch(ctx context.Context, definition schedule.Schedule, prefix string, when time.Time) {
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer s.release(definition.Name)
		fctx, cancel := context.WithTimeout(ctx, fireTimeout)
		defer cancel()
		if !s.fire(fctx, definition, prefix) {
			return
		}
		if definition.At == "" {
			s.settle(definition, when)
		}
	}()
}

func (s *scheduler) fire(ctx context.Context, definition schedule.Schedule, prefix string) bool {
	name, ok := s.target(ctx, definition)
	if !ok {
		return false
	}
	if definition.At != "" && !s.retireOneShot(definition) {
		return false
	}
	if !s.seed(name, prefix+definition.Task) {
		slog.Warn("schedule: no live session to hand the task to", keySchedule, definition.Name, keySession, name)
		return false
	}
	return true
}

func (s *scheduler) target(ctx context.Context, definition schedule.Schedule) (string, bool) {
	if definition.Session != "" {
		if s.live(definition.Session) {
			return definition.Session, true
		}
		slog.Warn("schedule: the target session is not there", keySchedule, definition.Name, keySession, definition.Session)
		return "", false
	}
	want := schedule.SessionName(definition)
	if s.live(want) {
		return want, true
	}
	if _, err := s.creator.Create(ctx, contracts.CreateSession{
		Name:    want,
		Agent:   definition.Agent,
		Project: definition.Project,
	}); err != nil {
		slog.Warn("schedule: could not open the session", keySchedule, definition.Name, keySession, want, "err", err)
		return "", false
	}
	return want, true
}

func (s *scheduler) live(name string) bool {
	sessions := s.sessions.SnapshotSessions()
	for idx := range sessions {
		sess := sessions[idx]
		if sess.Name == name && !sess.Archived {
			return true
		}
	}
	return false
}

func latePrefix(late time.Duration) string {
	if late <= 0 {
		return ""
	}
	return fmt.Sprintf("[This scheduled turn is %s late: its window passed while the daemon was down.]\n\n", late.Round(time.Minute))
}
