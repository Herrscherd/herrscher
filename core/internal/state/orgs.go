package state

import (
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/connection"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
)

// SnapshotOrgs returns a copy of the organisations.
func (s *State) SnapshotOrgs() []organisation.Org {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneOrgs(s.Orgs)
}

func cloneOrgs(orgs []organisation.Org) []organisation.Org {
	out := make([]organisation.Org, len(orgs))
	for idx := range orgs {
		out[idx] = orgs[idx].Clone()
	}
	return out
}

// FindOrg returns the organisation with the given name.
func (s *State) FindOrg(name string) (organisation.Org, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if idx := s.orgIndexLocked(name); idx >= 0 {
		return s.Orgs[idx].Clone(), true
	}
	return organisation.Org{}, false
}

// OrgRoleOf returns the role a person holds in an organisation, if they are a member.
func (s *State) OrgRoleOf(org, person string) (organisation.Role, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.orgRoleLocked(org, person)
}

// OrgOwnersOf returns the owners the organisations of a person stand for on their connections, in registration order.
func (s *State) OrgOwnersOf(person string) []string {
	names := s.OrgsOf(person)
	owners := make([]string, 0, len(names))
	for _, name := range names {
		owners = append(owners, organisation.Owner(name))
	}
	return owners
}

// OrgsOf returns the names of the organisations a person belongs to, in registration order.
func (s *State) OrgsOf(person string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var names []string
	for idx := range s.Orgs {
		if _, member := s.orgRoleLocked(s.Orgs[idx].Name, person); member {
			names = append(names, s.Orgs[idx].Name)
		}
	}
	return names
}

// RequireOrgRole refuses a person who holds neither the role nor a higher one in the organisation, or reports that there is no such organisation.
func (s *State) RequireOrgRole(org, person string, required organisation.Role) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := s.orgIndexLocked(org)
	if idx < 0 {
		return organisation.Unknown(org)
	}
	return s.Orgs[idx].Require(person, required)
}

// ConnectionsOfOrg lists the connections an organisation owns.
func (s *State) ConnectionsOfOrg(org string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	var owned []string
	for idx := range s.ConnectionMarks {
		if s.ConnectionMarks[idx].Owner == organisation.Owner(org) {
			owned = append(owned, s.ConnectionMarks[idx].ID)
		}
	}
	return owned
}

// CreateOrg registers an organisation whose creator is its first admin.
func (s *State) CreateOrg(name, creator string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.orgIndexLocked(name) >= 0 {
		return &organisation.RefusalError{Cause: organisation.ErrExists, Org: name}
	}
	previous := cloneOrgs(s.Orgs)
	s.Orgs = append(s.Orgs, organisation.Found(name, creator))
	return s.saveOrRevertLocked(func() { s.Orgs = previous })
}

// IssueInvite stores the digest of an invitation to an organisation, after dropping the expired ones.
func (s *State) IssueInvite(org string, role organisation.Role, issuer, digest string, expires, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.orgIndexLocked(org) < 0 {
		return organisation.Unknown(org)
	}
	previous := slices.Clone(s.OrgInvites)
	s.OrgInvites = append(pruneInvites(s.OrgInvites, now), organisation.Invite{Digest: digest, Org: org, Role: role, Issuer: issuer, ExpiresAt: expires})
	return s.saveOrRevertLocked(func() { s.OrgInvites = previous })
}

// AcceptInvite consumes an invitation and makes the person a member of its organisation with the invited role.
func (s *State) AcceptInvite(digest, person string, now time.Time) (organisation.Org, organisation.Role, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := slices.IndexFunc(s.OrgInvites, func(invite organisation.Invite) bool { return invite.Digest == digest })
	if idx < 0 {
		return organisation.Org{}, "", organisation.ErrInviteUnknown
	}
	invite := s.OrgInvites[idx]
	previousInvites, previousOrgs := slices.Clone(s.OrgInvites), cloneOrgs(s.Orgs)
	s.OrgInvites = slices.Delete(slices.Clone(s.OrgInvites), idx, idx+1)
	if invite.Expired(now) {
		return organisation.Org{}, "", errors.Join(organisation.ErrInviteExpired, s.saveOrRevertLocked(func() { s.OrgInvites = previousInvites }))
	}
	orgIdx := s.orgIndexLocked(invite.Org)
	if orgIdx < 0 {
		return organisation.Org{}, "", errors.Join(organisation.Unknown(invite.Org), s.saveOrRevertLocked(func() { s.OrgInvites = previousInvites }))
	}
	joined, role := s.Orgs[orgIdx].Joined(person, invite.Role)
	s.Orgs[orgIdx] = joined
	err := s.saveOrRevertLocked(func() { s.OrgInvites, s.Orgs = previousInvites, previousOrgs })
	return s.Orgs[orgIdx].Clone(), role, err
}

// LeaveOrg removes a person from an organisation. The last admin may leave only when they are alone in it.
func (s *State) LeaveOrg(org, person string, holdsSkills bool) error {
	return s.departOrg(org, person, organisation.Org.MayLeave, holdsSkills)
}

// RemoveOrgMember removes another member of an organisation on an admin's order. The last admin is never removed.
func (s *State) RemoveOrgMember(org, person string) error {
	return s.departOrg(org, person, organisation.Org.MayRemove, false)
}

func (s *State) departOrg(org, person string, admits func(organisation.Org, string) error, holdsSkills bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	orgIdx := s.orgIndexLocked(org)
	if orgIdx < 0 {
		return organisation.Unknown(org)
	}
	if err := admits(s.Orgs[orgIdx], person); err != nil {
		return err
	}
	if err := s.Orgs[orgIdx].MayEmpty(s.ownsConnectionLocked(org), holdsSkills); err != nil {
		return err
	}
	return s.dropMemberLocked(orgIdx, person)
}

func (s *State) dropMemberLocked(orgIdx int, person string) error {
	previousInvites, previousOrgs, previousGrants := slices.Clone(s.OrgInvites), cloneOrgs(s.Orgs), slices.Clone(s.AccessGrants)
	org := s.Orgs[orgIdx].Name
	s.AccessGrants = slices.DeleteFunc(slices.Clone(s.AccessGrants), func(grant connection.Grant) bool {
		return grant.Person == person && s.ownerLocked(grant.Connection) == organisation.Owner(org)
	})
	s.Orgs[orgIdx] = s.Orgs[orgIdx].Without(person)
	if len(s.Orgs[orgIdx].Members) == 0 {
		s.Orgs = slices.Delete(slices.Clone(s.Orgs), orgIdx, orgIdx+1)
		s.OrgInvites = slices.DeleteFunc(slices.Clone(s.OrgInvites), func(invite organisation.Invite) bool { return invite.Org == org })
	}
	return s.saveOrRevertLocked(func() { s.OrgInvites, s.Orgs, s.AccessGrants = previousInvites, previousOrgs, previousGrants })
}

func (s *State) ownsConnectionLocked(org string) bool {
	for idx := range s.ConnectionMarks {
		if s.ConnectionMarks[idx].Owner == organisation.Owner(org) {
			return true
		}
	}
	return false
}

// MoveConnectionToOrg makes an organisation the owner of a connection the daemon holds. The shares of the connection stay in place.
func (s *State) MoveConnectionToOrg(connID, org string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.orgIndexLocked(org) < 0 {
		return organisation.Unknown(org)
	}
	idx := s.markIndexLocked(connID)
	if idx < 0 {
		return fmt.Errorf("%w: %q", connection.ErrUnknown, connID)
	}
	if s.ConnectionMarks[idx].Owner == organisation.Owner(org) {
		return fmt.Errorf("%w: %q", organisation.ErrAlreadyOwns, connID)
	}
	previous := slices.Clone(s.ConnectionMarks)
	s.ConnectionMarks[idx].Owner = organisation.Owner(org)
	s.ConnectionMarks[idx].Default = false
	return s.saveOrRevertLocked(func() { s.ConnectionMarks = previous })
}

// RightOn resolves what a person may do on a connection. Ownership, membership and shares are all read here, so that a person who has left the organisation that owns a connection holds no right on it, its shares included.
func (s *State) RightOn(connID, person string) connection.Right {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rightOnLocked(connID, person)
}

func (s *State) rightOnLocked(connID, person string) connection.Right {
	owner := s.ownerLocked(connID)
	right := connection.Right{Kept: true}
	if org, isOrg := organisation.OfOwner(owner); isOrg {
		role, member := s.orgRoleLocked(org, person)
		right.Holds = member
		right.Manages = member && role == organisation.RoleAdmin
		right.Kept = member
	} else if owner == person {
		right.Holds = true
		right.Manages = true
	}
	if right.Kept {
		right.Share, right.Shared = s.shareOfLocked(connID, person)
	}
	return right
}

// ConnectionApprovers returns the persons who answer for a connection: its owner, or the admins of its organisation, or the local person when that organisation has none.
func (s *State) ConnectionApprovers(connID string) []string {
	owner := s.ConnectionOwner(connID)
	org, isOrg := organisation.OfOwner(owner)
	if !isOrg {
		return []string{owner}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var admins []string
	if idx := s.orgIndexLocked(org); idx >= 0 {
		admins = s.Orgs[idx].Admins()
	}
	if len(admins) == 0 {
		return []string{authz.LocalPersonID}
	}
	return admins
}

func (s *State) orgIndexLocked(name string) int {
	for idx := range s.Orgs {
		if s.Orgs[idx].Name == name {
			return idx
		}
	}
	return -1
}

func (s *State) orgRoleLocked(org, person string) (organisation.Role, bool) {
	idx := s.orgIndexLocked(org)
	if idx < 0 {
		return "", false
	}
	return s.Orgs[idx].RoleOf(person)
}

func pruneInvites(invites []organisation.Invite, now time.Time) []organisation.Invite {
	return dropExpired(invites, func(invite organisation.Invite) time.Time { return invite.ExpiresAt }, now)
}
