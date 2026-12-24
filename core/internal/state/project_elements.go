package state

import (
	"slices"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/schedule"
)

// SetProjectElementVisibility sets who may see one element of a project and journals the change under the name of actor. A public element gets a fresh opaque token, and moving it to any other visibility revokes that token. It returns the token of the element, empty unless it is public.
func (s *State) SetProjectElementVisibility(project string, kind projects.ElementKind, ref string, visibility projects.Visibility, actor authz.Actor, now time.Time) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := projects.ParseElementKind(string(kind)); err != nil {
		return "", err
	}
	if _, err := projects.ParseVisibility(string(visibility)); err != nil {
		return "", err
	}
	var token string
	err := s.changeProjectLocked(project, actor, func(target *projects.Project) error {
		reaches := func(kind projects.ElementKind, ref string) bool {
			return s.reachesProjectLocked(target.Name, kind, ref)
		}
		if err := target.RequireElement(kind, ref, reaches); err != nil {
			return err
		}
		token = target.SetElementVisibility(kind, ref, visibility, actor, now)
		return nil
	})
	return token, err
}

func (s *State) reachesProjectLocked(project string, kind projects.ElementKind, ref string) bool {
	if kind == projects.ElementSession {
		return s.sessionReachesLocked(project, ref)
	}
	return s.scheduleReachesLocked(project, ref)
}

func (s *State) sessionReachesLocked(project, session string) bool {
	idx, ok := s.sessionIndexLocked(session)
	if !ok {
		return false
	}
	pidx, found := s.projectOfSessionLocked(s.Sessions[idx])
	return found && s.Projects[pidx].Name == project
}

func (s *State) scheduleReachesLocked(project, name string) bool {
	idx := slices.IndexFunc(s.Schedules, func(sched schedule.Schedule) bool { return sched.Name == name })
	if idx < 0 {
		return false
	}
	reached, err := s.scheduleProjectsLocked(s.Schedules[idx])
	return err == nil && slices.ContainsFunc(reached, func(pidx int) bool { return s.Projects[pidx].Name == project })
}

// ProjectElementVisibility returns the visibility of one element of a project, or the start its kind gives when it has never been changed.
func (s *State) ProjectElementVisibility(project string, kind projects.ElementKind, ref string) projects.Visibility {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.projectIndexLocked(project)
	if !ok {
		return projects.DefaultElementVisibility(kind)
	}
	return s.Projects[idx].ElementVisibility(kind, ref)
}

// ElementVisibleTo reports whether a person may see one element of a project, on their own or with the token of a public element.
func (s *State) ElementVisibleTo(project string, kind projects.ElementKind, ref, person, token string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.projectIndexLocked(project)
	return ok && s.Projects[idx].ElementVisibleTo(kind, ref, person, token, s.inOrganisationLocked)
}
