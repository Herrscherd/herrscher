package state

import (
	"errors"
	"slices"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/organisation"
)

// ProjectInvite is a single-use invitation to join a project with a role. Only the digest of the token is kept.
type ProjectInvite struct {
	Digest    string      `json:"digest"`
	Project   string      `json:"project"`
	Role      ProjectRole `json:"role"`
	Issuer    string      `json:"issuer"`
	ExpiresAt time.Time   `json:"expiresAt"`
}

// IssueProjectInvite stores the digest of an invitation to a governed project, after an admin of the project issued it and dropping the expired ones.
func (s *State) IssueProjectInvite(project string, role ProjectRole, issuer Actor, digest string, expires, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if role.rank() == 0 {
		return ErrUnknownProjectRole
	}
	if err := issuer.RequireLinked(); err != nil {
		return err
	}
	if err := s.requireProjectAdminLocked(project, issuer); err != nil {
		return err
	}
	idx, _ := s.projectIndexLocked(project)
	if !s.Projects[idx].governed() {
		return ErrProjectNotGoverned
	}
	previous := slices.Clone(s.ProjectInvites)
	invite := ProjectInvite{Digest: digest, Project: s.Projects[idx].ID, Role: role, Issuer: issuer.Person, ExpiresAt: expires}
	s.ProjectInvites = append(dropExpired(s.ProjectInvites, func(held ProjectInvite) time.Time { return held.ExpiresAt }, now), invite)
	return s.saveOrRevertLocked(func() { s.ProjectInvites = previous })
}

// AcceptProjectInvite consumes an invitation and adds the person to its project with the invited role, as AddProjectMember does. It returns the project name and the role granted.
func (s *State) AcceptProjectInvite(digest string, joiner Actor, now time.Time) (string, ProjectRole, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := joiner.RequireLinked(); err != nil {
		return "", "", err
	}
	idx := slices.IndexFunc(s.ProjectInvites, func(invite ProjectInvite) bool { return invite.Digest == digest })
	if idx < 0 {
		return "", "", organisation.ErrInviteUnknown
	}
	invite := s.ProjectInvites[idx]
	previousInvites, previousProjects := slices.Clone(s.ProjectInvites), s.cloneProjectsLocked()
	revert := func() { s.ProjectInvites, s.Projects = previousInvites, previousProjects }
	s.ProjectInvites = slices.Delete(slices.Clone(s.ProjectInvites), idx, idx+1)
	if !now.Before(invite.ExpiresAt) {
		return "", "", errors.Join(organisation.ErrInviteExpired, s.saveOrRevertLocked(revert))
	}
	pidx, found := s.projectIndexByIDLocked(invite.Project)
	if !found {
		return "", "", errors.Join(ErrNoProject, s.saveOrRevertLocked(revert))
	}
	if err := s.requireRoleAtLocked(pidx, PersonActor(invite.Issuer), ProjectRoleAdmin); err != nil {
		return "", "", errors.Join(err, s.saveOrRevertLocked(revert))
	}
	if err := s.checkMemberLocked(joiner.Person); err != nil {
		return "", "", errors.Join(err, s.saveOrRevertLocked(revert))
	}
	if err := addMemberTo(&s.Projects[pidx], joiner.Person, invite.Role, joiner, now); err != nil {
		revert()
		return "", "", err
	}
	return s.Projects[pidx].Name, invite.Role, s.saveOrRevertLocked(revert)
}

// RevokeProjectInvite drops an unused invitation so its token no longer joins, on behalf of an admin of its project. It returns the project name.
func (s *State) RevokeProjectInvite(digest string, actor Actor) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := slices.IndexFunc(s.ProjectInvites, func(invite ProjectInvite) bool { return invite.Digest == digest })
	if idx < 0 {
		return "", organisation.ErrInviteUnknown
	}
	pidx, found := s.projectIndexByIDLocked(s.ProjectInvites[idx].Project)
	if !found {
		return "", ErrNoProject
	}
	if err := s.requireRoleAtLocked(pidx, actor, ProjectRoleAdmin); err != nil {
		return "", err
	}
	previous := s.ProjectInvites
	s.ProjectInvites = slices.Delete(slices.Clone(previous), idx, idx+1)
	return s.Projects[pidx].Name, s.saveOrRevertLocked(func() { s.ProjectInvites = previous })
}
