package state

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
)

// OrgRole is the role a person holds in an organisation. It is not a daemon role: an organisation admin gets no authz role from it.
type OrgRole string

const (
	// OrgRoleAdmin may invite people, move connections into the organisation and see its members' usage.
	OrgRoleAdmin OrgRole = "admin"
	// OrgRoleMember may use the connections the organisation owns and see its members.
	OrgRoleMember OrgRole = "member"
)

// OrgOwnerPrefix marks the owner of a connection that belongs to an organisation rather than to a person.
const OrgOwnerPrefix = "org:"

var (
	// ErrOrgExists reports an add of an organisation name that is already registered.
	ErrOrgExists = errors.New("the organisation already exists")
	// ErrOrgUnknown reports a reference to an organisation that the daemon does not hold.
	ErrOrgUnknown = errors.New("no such organisation")
	// ErrOrgNotMember reports an action by a person who is not a member of the organisation.
	ErrOrgNotMember = errors.New("the person is not a member of the organisation")
	// ErrOrgRole reports an action by a member whose role in the organisation is too low.
	ErrOrgRole = errors.New("the person's role in the organisation is too low for this action")
	// ErrOrgLastAdmin reports a departure that would leave an organisation with members and no admin.
	ErrOrgLastAdmin = errors.New("the last admin cannot leave while other members remain")
	// ErrOrgOwnsConnections reports a departure of the last member of an organisation that still owns connections.
	ErrOrgOwnsConnections = errors.New("the organisation still owns connections, so its last member cannot leave")
	// ErrConnectionNotMember reports a request or an answer that would reach an organisation connection for a person who is not a member of its organisation.
	ErrConnectionNotMember = clitext.NewSentinel(clitext.HostFaultConnectionNotMember, "herrscher: this connection belongs to an organisation, and only its members can ask for it or use it: join the organisation again to get access")
	// ErrConnectionAlreadyInOrg reports a move of a connection the organisation already owns.
	ErrConnectionAlreadyInOrg = errors.New("the connection already belongs to this organisation")
	// ErrInviteUnknown reports an invitation that is not held, or was already used.
	ErrInviteUnknown = errors.New("no such invitation, or it was already used")
	// ErrInviteExpired reports an invitation past its expiry, which is then dropped.
	ErrInviteExpired = errors.New("the invitation has expired")
)

// Org is an organisation: a set of people who own connections together.
type Org struct {
	Name    string      `json:"name"`
	Members []OrgMember `json:"members,omitempty"`
}

// OrgMember is one person's membership of an organisation.
type OrgMember struct {
	Person string  `json:"person"`
	Role   OrgRole `json:"role"`
}

// OrgInvite is a single-use invitation to join an organisation. Only the digest of the token is kept.
type OrgInvite struct {
	Digest    string    `json:"digest"`
	Org       string    `json:"org"`
	Role      OrgRole   `json:"role"`
	Issuer    string    `json:"issuer"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// OrgRoleError reports the role an organisation action needs when the person holds a lower one or none.
type OrgRoleError struct {
	Org      string
	Person   string
	Required OrgRole
}

// Error names the organisation, the person and the role the action needs.
func (e *OrgRoleError) Error() string {
	return fmt.Sprintf("%s: %q needs the role %q in organisation %q", ErrOrgRole, e.Person, e.Required, e.Org)
}

// Is matches ErrOrgRole, so callers can test the sentinel without the role.
func (e *OrgRoleError) Is(target error) bool {
	return target == ErrOrgRole
}

// OrgOwner is the owner value a connection of an organisation carries.
func OrgOwner(org string) string {
	return OrgOwnerPrefix + org
}

// OrgOfOwner returns the organisation a connection owner names, if it names one.
func OrgOfOwner(owner string) (string, bool) {
	return strings.CutPrefix(owner, OrgOwnerPrefix)
}

// InviteDigest is the value the daemon stores in place of an invitation token.
func InviteDigest(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// SnapshotOrgs returns a copy of the organisations.
func (s *State) SnapshotOrgs() []Org {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneOrgs(s.Orgs)
}

func cloneOrgs(orgs []Org) []Org {
	out := make([]Org, len(orgs))
	for idx := range orgs {
		out[idx] = orgs[idx]
		out[idx].Members = slices.Clone(orgs[idx].Members)
	}
	return out
}

// FindOrg returns the organisation with the given name.
func (s *State) FindOrg(name string) (Org, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if idx := s.orgIndexLocked(name); idx >= 0 {
		return cloneOrgs(s.Orgs[idx : idx+1])[0], true
	}
	return Org{}, false
}

// OrgRoleOf returns the role a person holds in an organisation, if they are a member.
func (s *State) OrgRoleOf(org, person string) (OrgRole, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.orgRoleLocked(org, person)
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

// RequireOrgRole reports ErrOrgUnknown, ErrOrgNotMember or an OrgRoleError unless the person holds the role or a higher one.
func (s *State) RequireOrgRole(org, person string, required OrgRole) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.orgIndexLocked(org) < 0 {
		return fmt.Errorf("%w: %q", ErrOrgUnknown, org)
	}
	role, member := s.orgRoleLocked(org, person)
	if !member {
		return fmt.Errorf("%w: %q in %q", ErrOrgNotMember, person, org)
	}
	if required == OrgRoleAdmin && role != OrgRoleAdmin {
		return &OrgRoleError{Org: org, Person: person, Required: required}
	}
	return nil
}

// CreateOrg registers an organisation whose creator is its first admin.
func (s *State) CreateOrg(name, creator string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.orgIndexLocked(name) >= 0 {
		return fmt.Errorf("%w: %q", ErrOrgExists, name)
	}
	previous := cloneOrgs(s.Orgs)
	s.Orgs = append(s.Orgs, Org{Name: name, Members: []OrgMember{{Person: creator, Role: OrgRoleAdmin}}})
	return s.saveOrRevertLocked(func() { s.Orgs = previous })
}

// IssueInvite stores the digest of an invitation to an organisation, after dropping the expired ones.
func (s *State) IssueInvite(org string, role OrgRole, issuer, digest string, expires, now time.Time) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.orgIndexLocked(org) < 0 {
		return fmt.Errorf("%w: %q", ErrOrgUnknown, org)
	}
	previous := slices.Clone(s.OrgInvites)
	s.OrgInvites = append(pruneInvites(s.OrgInvites, now), OrgInvite{Digest: digest, Org: org, Role: role, Issuer: issuer, ExpiresAt: expires})
	return s.saveOrRevertLocked(func() { s.OrgInvites = previous })
}

// AcceptInvite consumes an invitation and makes the person a member of its organisation with the invited role.
func (s *State) AcceptInvite(digest, person string, now time.Time) (Org, OrgRole, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx := slices.IndexFunc(s.OrgInvites, func(invite OrgInvite) bool { return invite.Digest == digest })
	if idx < 0 {
		return Org{}, "", ErrInviteUnknown
	}
	invite := s.OrgInvites[idx]
	previousInvites, previousOrgs := slices.Clone(s.OrgInvites), cloneOrgs(s.Orgs)
	s.OrgInvites = slices.Delete(slices.Clone(s.OrgInvites), idx, idx+1)
	if !now.Before(invite.ExpiresAt) {
		return Org{}, "", errors.Join(ErrInviteExpired, s.saveOrRevertLocked(func() { s.OrgInvites = previousInvites }))
	}
	orgIdx := s.orgIndexLocked(invite.Org)
	if orgIdx < 0 {
		return Org{}, "", errors.Join(fmt.Errorf("%w: %q", ErrOrgUnknown, invite.Org), s.saveOrRevertLocked(func() { s.OrgInvites = previousInvites }))
	}
	role, member := s.orgRoleLocked(invite.Org, person)
	if !member {
		s.Orgs[orgIdx].Members = append(s.Orgs[orgIdx].Members, OrgMember{Person: person, Role: invite.Role})
		role = invite.Role
	}
	err := s.saveOrRevertLocked(func() { s.OrgInvites, s.Orgs = previousInvites, previousOrgs })
	return cloneOrgs(s.Orgs[orgIdx : orgIdx+1])[0], role, err
}

// LeaveOrg removes a person from an organisation. The last admin may leave only when they are alone in it.
// The last member may leave only when the organisation owns no connection, and then the organisation is dropped with its invitations.
func (s *State) LeaveOrg(org, person string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	orgIdx := s.orgIndexLocked(org)
	if orgIdx < 0 {
		return fmt.Errorf("%w: %q", ErrOrgUnknown, org)
	}
	role, member := s.orgRoleLocked(org, person)
	if !member {
		return fmt.Errorf("%w: %q in %q", ErrOrgNotMember, person, org)
	}
	if role == OrgRoleAdmin && s.otherAdminsLocked(orgIdx, person) == 0 && len(s.Orgs[orgIdx].Members) > 1 {
		return fmt.Errorf("%w: %q", ErrOrgLastAdmin, org)
	}
	return s.dropMemberLocked(orgIdx, person)
}

// RemoveOrgMember removes another member of an organisation on an admin's order. The last admin is never removed.
func (s *State) RemoveOrgMember(org, person string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	orgIdx := s.orgIndexLocked(org)
	if orgIdx < 0 {
		return fmt.Errorf("%w: %q", ErrOrgUnknown, org)
	}
	role, member := s.orgRoleLocked(org, person)
	if !member {
		return fmt.Errorf("%w: %q in %q", ErrOrgNotMember, person, org)
	}
	if role == OrgRoleAdmin && s.otherAdminsLocked(orgIdx, person) == 0 {
		return fmt.Errorf("%w: %q", ErrOrgLastAdmin, org)
	}
	return s.dropMemberLocked(orgIdx, person)
}

func (s *State) dropMemberLocked(orgIdx int, person string) error {
	if len(s.Orgs[orgIdx].Members) == 1 && s.ownsConnectionLocked(s.Orgs[orgIdx].Name) {
		return fmt.Errorf("%w: %q", ErrOrgOwnsConnections, s.Orgs[orgIdx].Name)
	}
	previousInvites, previousOrgs, previousGrants := slices.Clone(s.OrgInvites), cloneOrgs(s.Orgs), slices.Clone(s.AccessGrants)
	org := s.Orgs[orgIdx].Name
	s.AccessGrants = slices.DeleteFunc(slices.Clone(s.AccessGrants), func(grant AccessGrant) bool {
		return grant.Person == person && s.ownerLocked(grant.Connection) == OrgOwner(org)
	})
	s.Orgs[orgIdx].Members = slices.DeleteFunc(slices.Clone(s.Orgs[orgIdx].Members), func(m OrgMember) bool { return m.Person == person })
	if len(s.Orgs[orgIdx].Members) == 0 {
		s.Orgs = slices.Delete(slices.Clone(s.Orgs), orgIdx, orgIdx+1)
		s.OrgInvites = slices.DeleteFunc(slices.Clone(s.OrgInvites), func(invite OrgInvite) bool { return invite.Org == org })
	}
	return s.saveOrRevertLocked(func() { s.OrgInvites, s.Orgs, s.AccessGrants = previousInvites, previousOrgs, previousGrants })
}

func (s *State) ownsConnectionLocked(org string) bool {
	for idx := range s.ConnectionMarks {
		if s.ConnectionMarks[idx].Owner == OrgOwner(org) {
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
		return fmt.Errorf("%w: %q", ErrOrgUnknown, org)
	}
	idx := s.markIndexLocked(connID)
	if idx < 0 {
		return fmt.Errorf("%w: %q", ErrConnectionUnknown, connID)
	}
	if s.ConnectionMarks[idx].Owner == OrgOwner(org) {
		return fmt.Errorf("%w: %q", ErrConnectionAlreadyInOrg, connID)
	}
	previous := slices.Clone(s.ConnectionMarks)
	s.ConnectionMarks[idx].Owner = OrgOwner(org)
	s.ConnectionMarks[idx].Default = false
	return s.saveOrRevertLocked(func() { s.ConnectionMarks = previous })
}

// Right is what a person may do on a connection, resolved by RightOn from its owner, the organisation that owns it and the shares.
type Right struct {
	Holds   bool
	Manages bool
	Kept    bool
	Shared  bool
	Share   Share
}

// RightOn resolves what a person may do on a connection. Ownership, membership and shares are all read here, so that a person who has left the organisation that owns a connection holds no right on it, its shares included.
func (s *State) RightOn(connID, person string) Right {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rightOnLocked(connID, person)
}

func (s *State) rightOnLocked(connID, person string) Right {
	owner := s.ownerLocked(connID)
	right := Right{Kept: true}
	if org, isOrg := OrgOfOwner(owner); isOrg {
		role, member := s.orgRoleLocked(org, person)
		right.Holds = member
		right.Manages = member && role == OrgRoleAdmin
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
	org, isOrg := OrgOfOwner(owner)
	if !isOrg {
		return []string{owner}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var admins []string
	if idx := s.orgIndexLocked(org); idx >= 0 {
		for _, member := range s.Orgs[idx].Members {
			if member.Role == OrgRoleAdmin {
				admins = append(admins, member.Person)
			}
		}
	}
	if len(admins) == 0 {
		return []string{LocalPersonID}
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

func (s *State) orgRoleLocked(org, person string) (OrgRole, bool) {
	idx := s.orgIndexLocked(org)
	if idx < 0 {
		return "", false
	}
	for _, member := range s.Orgs[idx].Members {
		if member.Person == person {
			return member.Role, true
		}
	}
	return "", false
}

func (s *State) otherAdminsLocked(orgIdx int, person string) int {
	count := 0
	for _, member := range s.Orgs[orgIdx].Members {
		if member.Role == OrgRoleAdmin && member.Person != person {
			count++
		}
	}
	return count
}

func pruneInvites(invites []OrgInvite, now time.Time) []OrgInvite {
	return slices.DeleteFunc(slices.Clone(invites), func(invite OrgInvite) bool { return !now.Before(invite.ExpiresAt) })
}
