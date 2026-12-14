package state

import (
	"errors"
	"fmt"
	"slices"

	"github.com/Herrscherd/herrscher/core/internal/schedule"
)

// SnapshotSchedules returns a copy of the schedules. A copy, not the slice: the
// firing loop iterates it outside the mutex, and lending it the live array
// would race a read against every write.
func (s *State) SnapshotSchedules() []schedule.Schedule {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]schedule.Schedule(nil), s.Schedules...)
}

// RequireScheduleCreator admits a schedule whose creator still writes every project it reaches: the one it names and the one of its target session. A schedule naming a project that does not exist is refused.
func (s *State) RequireScheduleCreator(sched schedule.Schedule) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if sched.CreatedBy == LocalPersonID {
		return nil
	}
	reached, err := s.scheduleProjectsLocked(sched)
	if err != nil {
		return err
	}
	for _, idx := range reached {
		if err := s.requireRoleAtLocked(idx, s.creatorActorLocked(sched.CreatedBy), ProjectRoleWrite); err != nil {
			return err
		}
	}
	return nil
}

func (s *State) scheduleProjectsLocked(sched schedule.Schedule) ([]int, error) {
	var reached []int
	if sched.Project != "" {
		idx, ok := s.projectIndexLocked(sched.Project)
		if !ok {
			return nil, fmt.Errorf("%w: %q", ErrNoProject, sched.Project)
		}
		reached = append(reached, idx)
	}
	if sched.Session == "" {
		return reached, nil
	}
	idx, ok := s.sessionIndexLocked(sched.Session)
	if !ok {
		return reached, nil
	}
	sess := s.Sessions[idx]
	if sess.ProjectID == "" && sess.Project == "" {
		return reached, nil
	}
	pidx, found := s.projectOfSessionLocked(sess)
	if !found {
		return nil, fmt.Errorf("%w: %q", ErrNoProject, sess.Project)
	}
	return append(reached, pidx), nil
}

func (s *State) ensureScheduleCreatorsLocked() bool {
	dirty := false
	for idx := range s.Schedules {
		if s.Schedules[idx].CreatedBy == "" {
			s.Schedules[idx].CreatedBy = LocalPersonID
			dirty = true
		}
	}
	return dirty
}

// ErrScheduleExists reports an attempt to add a schedule under a name already taken.
var ErrScheduleExists = errors.New("a schedule with this name already exists")

// AddSchedule adds a schedule that must not exist yet, checking the name and writing under one lock.
func (s *State) AddSchedule(sched schedule.Schedule) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if slices.ContainsFunc(s.Schedules, func(existing schedule.Schedule) bool { return existing.Name == sched.Name }) {
		return fmt.Errorf("%w: %q", ErrScheduleExists, sched.Name)
	}
	previous := slices.Clone(s.Schedules)
	s.Schedules = append(s.Schedules, sched)
	return s.saveOrRevertLocked(func() { s.Schedules = previous })
}

// PutSchedule adds or replaces a schedule, by name.
func (s *State) PutSchedule(sched schedule.Schedule) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	previous := slices.Clone(s.Schedules)
	for idx := range s.Schedules {
		if s.Schedules[idx].Name == sched.Name {
			s.Schedules[idx] = sched
			return s.saveOrRevertLocked(func() { s.Schedules = previous })
		}
	}
	s.Schedules = append(s.Schedules, sched)
	return s.saveOrRevertLocked(func() { s.Schedules = previous })
}

func (s *State) requireScheduleManageLocked(sched schedule.Schedule, actor Actor) error {
	if actor.Person == LocalPersonID {
		return nil
	}
	reached, err := s.scheduleProjectsLocked(sched)
	if err != nil {
		return err
	}
	for _, pidx := range reached {
		if err := s.requireRoleAtLocked(pidx, actor, ProjectRoleWrite); err != nil {
			return err
		}
	}
	return nil
}

// RemoveSchedule drops a schedule and reports whether it was there.
func (s *State) RemoveSchedule(name string, actor Actor) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.Schedules {
		if s.Schedules[idx].Name == name {
			if err := s.requireScheduleManageLocked(s.Schedules[idx], actor); err != nil {
				return false, err
			}
			previous := slices.Clone(s.Schedules)
			s.Schedules = append(s.Schedules[:idx], s.Schedules[idx+1:]...)
			return true, s.saveOrRevertLocked(func() { s.Schedules = previous })
		}
	}
	return false, nil
}

// SetSchedulePaused suspends or resumes a schedule and reports whether it was
// there.
func (s *State) SetSchedulePaused(name string, paused bool, actor Actor) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.Schedules {
		if s.Schedules[idx].Name == name {
			if err := s.requireScheduleManageLocked(s.Schedules[idx], actor); err != nil {
				return false, err
			}
			return true, setAndSaveLocked(s, &s.Schedules[idx].Paused, paused)
		}
	}
	return false, nil
}

// StampScheduleRun advances LastRun. An unknown name is not an error: the
// schedule may have been removed between the tick and the end of the turn, and
// the firing loop has nothing to hold against an operator who changed their
// mind.
func (s *State) StampScheduleRun(name, stampedAt string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for idx := range s.Schedules {
		if s.Schedules[idx].Name == name {
			return setAndSaveLocked(s, &s.Schedules[idx].LastRun, stampedAt)
		}
	}
	return nil
}
