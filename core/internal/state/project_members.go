package state

import (
	"fmt"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/projects"
)

// RequireProjectRole reports projects.ErrUnknown, projects.ErrNotMember or a projects.RoleError unless the person holds the role or a higher one.
func (s *State) RequireProjectRole(project string, actor authz.Actor, required projects.Role) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.requireProjectRoleLocked(project, actor, required)
}

// RequireProjectAdmin admits the admins of a project, and on an open project only the local person, who alone may turn it into a governed one.
func (s *State) RequireProjectAdmin(project string, actor authz.Actor) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.requireProjectAdminLocked(project, actor)
}

func (s *State) requireProjectAdminLocked(project string, actor authz.Actor) error {
	idx, ok := s.projectIndexLocked(project)
	if !ok {
		return projects.Unknown(project)
	}
	return s.Projects[idx].RequireAdmin(actor, s.inOrganisationLocked)
}

// RequireSessionProjectRole applies RequireProjectRole to the project a session belongs to, found by its identifier. A session without a project needs no role.
func (s *State) RequireSessionProjectRole(session string, actor authz.Actor, required projects.Role) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(session)
	if !ok {
		return fmt.Errorf("%w: %q", errNoSession, session)
	}
	pidx, found := s.projectOfSessionLocked(s.Sessions[idx])
	if !found {
		return nil
	}
	return s.requireRoleAtLocked(pidx, actor, required)
}

// RequireSessionMemoryRole admits a person whose role in the session's memory project is at least required.
func (s *State) RequireSessionMemoryRole(session string, actor authz.Actor, required projects.Role) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(session)
	if !ok {
		return fmt.Errorf("%w: %q", errNoSession, session)
	}
	pidx, found := s.memoryProjectOfSessionLocked(s.Sessions[idx])
	if !found {
		return nil
	}
	return s.requireRoleAtLocked(pidx, actor, required)
}

func (s *State) memoryProjectOfSessionLocked(sess Session) (int, bool) {
	if sess.MemoryProjectID != "" {
		return s.projectIndexByIDLocked(sess.MemoryProjectID)
	}
	if sess.MemoryProject != "" {
		return s.projectIndexLocked(sess.MemoryProject)
	}
	return s.projectOfSessionLocked(sess)
}

func (s *State) requireProjectRoleLocked(project string, actor authz.Actor, required projects.Role) error {
	idx, ok := s.projectIndexLocked(project)
	if !ok {
		return projects.Unknown(project)
	}
	return s.requireRoleAtLocked(idx, actor, required)
}

func (s *State) requireRoleAtLocked(idx int, actor authz.Actor, required projects.Role) error {
	return s.Projects[idx].Require(actor, required, s.inOrganisationLocked)
}

func (s *State) inOrganisationLocked(org, person string) bool {
	_, member := s.orgRoleLocked(org, person)
	return member
}

// ProjectVisibleTo reports whether a person may see a project, by its visibility.
func (s *State) ProjectVisibleTo(project, person string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.projectIndexLocked(project)
	return ok && s.Projects[idx].VisibleTo(person, s.inOrganisationLocked)
}

// ProjectHostFor returns the host a session in the project runs on. An empty request takes the project's first host. A project that names no host accepts any request.
func (s *State) ProjectHostFor(project, requested string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.projectIndexLocked(project)
	if !ok {
		return requested, nil
	}
	return s.Projects[idx].HostFor(requested)
}

// SessionProjectHost applies ProjectHostFor to the project a session belongs to, found by its identifier. A session without a project accepts any host.
func (s *State) SessionProjectHost(session, requested string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, ok := s.sessionIndexLocked(session)
	if !ok {
		return "", fmt.Errorf("%w: %q", errNoSession, session)
	}
	pidx, found := s.projectOfSessionLocked(s.Sessions[idx])
	if !found {
		return requested, nil
	}
	return s.Projects[pidx].HostFor(requested)
}

// AddProjectMember adds a person or an organisation to a project with a role, and journals it under the name of actor.
func (s *State) AddProjectMember(project, member string, role projects.Role, actor authz.Actor, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := role.Require(); err != nil {
		return err
	}
	if err := actor.RequireLinked(); err != nil {
		return err
	}
	if err := s.checkMemberLocked(member); err != nil {
		return err
	}
	return s.changeProjectLocked(project, actor, func(target *projects.Project) error {
		return target.AddMember(member, role, actor, now)
	})
}

// RemoveProjectMember removes a person or an organisation from a project.
func (s *State) RemoveProjectMember(project, member string, actor authz.Actor, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.changeProjectLocked(project, actor, func(target *projects.Project) error {
		return target.RemoveMember(member, s.ownerLocked, actor, now)
	})
}

// SetProjectMemberRole changes the role of a member. The last owner cannot be demoted.
func (s *State) SetProjectMemberRole(project, member string, role projects.Role, actor authz.Actor, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.changeProjectLocked(project, actor, func(target *projects.Project) error {
		return target.SetMemberRole(member, role, actor, now)
	})
}

// AddProjectHost declares a host the project lives on. The host must be registered.
func (s *State) AddProjectHost(project, host string, actor authz.Actor, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.hostRecordedLocked(host) {
		return fmt.Errorf("%w: %q", projects.ErrHostUnregistered, host)
	}
	return s.changeProjectLocked(project, actor, func(target *projects.Project) error {
		return target.AddHost(host, actor, now)
	})
}

// SetProjectVisibility sets who may see a project beyond its members.
func (s *State) SetProjectVisibility(project string, visibility projects.Visibility, actor authz.Actor, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.changeProjectLocked(project, actor, func(target *projects.Project) error {
		return target.SetVisibility(visibility, actor, now)
	})
}

// AttachProjectConnection attaches a connection the daemon holds to a project. The connection keeps its owner.
func (s *State) AttachProjectConnection(project, connID string, actor authz.Actor, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.markIndexLocked(connID) < 0 {
		return fmt.Errorf("%w: %q", connection.ErrUnknown, connID)
	}
	return s.changeProjectLocked(project, actor, func(target *projects.Project) error {
		return target.AttachConnection(connID, actor, now)
	})
}

func (s *State) changeProjectLocked(project string, actor authz.Actor, change func(*projects.Project) error) error {
	idx, ok := s.projectIndexLocked(project)
	if !ok {
		return projects.Unknown(project)
	}
	if err := s.requireRoleAtLocked(idx, actor, projects.RoleAdmin); err != nil {
		return err
	}
	previous := s.cloneProjectsLocked()
	if err := change(&s.Projects[idx]); err != nil {
		s.Projects = previous
		return err
	}
	return s.saveProjectsLocked(previous)
}

func (s *State) checkMemberLocked(member string) error {
	if org, isOrg := organisation.OfOwner(member); isOrg {
		if s.orgIndexLocked(org) < 0 {
			return fmt.Errorf("%w: %q", projects.ErrMemberUnknown, member)
		}
		return nil
	}
	if s.personIndexLocked(member) < 0 {
		return fmt.Errorf("%w: %q", projects.ErrMemberUnknown, member)
	}
	return nil
}

func (s *State) hostRecordedLocked(name string) bool {
	for idx := range s.Hosts {
		if s.Hosts[idx].Name == name {
			return true
		}
	}
	return false
}
