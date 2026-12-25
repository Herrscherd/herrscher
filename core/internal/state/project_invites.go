package state

import (
	"errors"
	"slices"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/projects"
)

// IssueProjectInvite stores the digest of an invitation to a governed project, after an admin of the project issued it and dropping the expired ones.
func (s *State) IssueProjectInvite(project string, role projects.Role, issuer authz.Actor, digest string, expires, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := role.Require(); err != nil {
		return err
	}
	if err := issuer.RequireLinked(); err != nil {
		return err
	}
	if err := s.requireProjectAdminLocked(project, issuer); err != nil {
		return err
	}
	idx, _ := s.projectIndexLocked(project)
	if !s.Projects[idx].Governed() {
		return projects.ErrNotGoverned
	}
	previous := slices.Clone(s.ProjectInvites)
	invite := projects.Invite{Digest: digest, Project: s.Projects[idx].ID, Role: role, Issuer: issuer.Person, ExpiresAt: expires}
	s.ProjectInvites = append(dropExpired(s.ProjectInvites, func(held projects.Invite) time.Time { return held.ExpiresAt }, now), invite)
	return s.saveOrRevertLocked(func() { s.ProjectInvites = previous })
}

// AcceptProjectInvite consumes an invitation and adds the person to its project with the invited role, as AddProjectMember does. It returns the project name and the role granted.
func (s *State) AcceptProjectInvite(digest string, joiner authz.Actor, now time.Time) (string, projects.Role, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := joiner.RequireLinked(); err != nil {
		return "", "", err
	}
	idx := slices.IndexFunc(s.ProjectInvites, func(invite projects.Invite) bool { return invite.Digest == digest })
	if idx < 0 {
		return "", "", organisation.ErrInviteUnknown
	}
	invite := s.ProjectInvites[idx]
	previousInvites, previousProjects := slices.Clone(s.ProjectInvites), s.cloneProjectsLocked()
	revert := func() { s.ProjectInvites, s.Projects = previousInvites, previousProjects }
	s.ProjectInvites = slices.Delete(slices.Clone(s.ProjectInvites), idx, idx+1)
	if invite.Expired(now) {
		return "", "", errors.Join(organisation.ErrInviteExpired, s.saveOrRevertLocked(revert))
	}
	pidx, found := s.projectIndexByIDLocked(invite.Project)
	if !found {
		return "", "", errors.Join(projects.ErrUnknown, s.saveOrRevertLocked(revert))
	}
	if err := s.requireRoleAtLocked(pidx, authz.PersonActor(invite.Issuer), projects.RoleAdmin); err != nil {
		return "", "", errors.Join(err, s.saveOrRevertLocked(revert))
	}
	if err := s.checkMemberLocked(joiner.Person); err != nil {
		return "", "", errors.Join(err, s.saveOrRevertLocked(revert))
	}
	if err := s.Projects[pidx].AddMember(joiner.Person, invite.Role, joiner, now); err != nil {
		revert()
		return "", "", err
	}
	return s.Projects[pidx].Name, invite.Role, s.saveOrRevertLocked(revert)
}

// RevokeProjectInvite drops an unused invitation so its token no longer joins, on behalf of an admin of its project. It returns the project name.
func (s *State) RevokeProjectInvite(digest string, actor authz.Actor) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := slices.IndexFunc(s.ProjectInvites, func(invite projects.Invite) bool { return invite.Digest == digest })
	if idx < 0 {
		return "", organisation.ErrInviteUnknown
	}
	pidx, found := s.projectIndexByIDLocked(s.ProjectInvites[idx].Project)
	if !found {
		return "", projects.ErrUnknown
	}
	if err := s.requireRoleAtLocked(pidx, actor, projects.RoleAdmin); err != nil {
		return "", err
	}
	previous := s.ProjectInvites
	s.ProjectInvites = slices.Delete(slices.Clone(previous), idx, idx+1)
	return s.Projects[pidx].Name, s.saveOrRevertLocked(func() { s.ProjectInvites = previous })
}
