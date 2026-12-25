package projects

import (
	"fmt"
	"slices"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
)

// Role is what a member may do in a project. It is a third axis, apart from the daemon's roles and an organisation's.
type Role string

const (
	// RoleAdmin owns the project: it manages the members, the hosts and the visibility.
	RoleAdmin Role = "admin"
	// RoleWrite launches sessions in the project and writes its memory.
	RoleWrite Role = "write"
	// RoleRead sees the project and launches nothing.
	RoleRead Role = "read"
)

// Roles lists every project role, from the most powerful to the least.
func Roles() []Role {
	return []Role{RoleAdmin, RoleWrite, RoleRead}
}

// ParseRole reads a project role word, one of the values of Roles.
func ParseRole(text string) (Role, error) {
	role, known := parseClosed(text, Roles())
	if !known {
		return "", fmt.Errorf("%w: %q", ErrUnknownRole, text)
	}
	return role, nil
}

// Require reports ErrUnknownRole unless the role is one of Roles.
func (r Role) Require() error {
	if r.rank() == 0 {
		return fmt.Errorf("%w: %q", ErrUnknownRole, r)
	}
	return nil
}

// LabelKey returns the catalog key of the word a person reads for the role.
func (r Role) LabelKey() clitext.Key {
	switch r {
	case RoleAdmin:
		return clitext.ProjectRoleLabelAdmin
	case RoleWrite:
		return clitext.ProjectRoleLabelWrite
	case RoleRead:
		return clitext.ProjectRoleLabelRead
	}
	return ""
}

const (
	rankRead = iota + 1
	rankWrite
	rankAdmin
)

func (r Role) rank() int {
	switch r {
	case RoleAdmin:
		return rankAdmin
	case RoleWrite:
		return rankWrite
	case RoleRead:
		return rankRead
	}
	return 0
}

// Member is one member of a project: a registered person, or an organisation written org:<name>, whose role its members inherit.
type Member struct {
	Member string `json:"member"`
	Role   Role   `json:"role"`
}

// InOrganisation reports whether a person is a member of an organisation.
type InOrganisation func(org, person string) bool

// Require reports ErrNotMember or a RoleError unless the actor holds the role or a higher one. An open project admits every actor.
func (p *Project) Require(actor authz.Actor, required Role, belongs InOrganisation) error {
	if !p.Governed() {
		return nil
	}
	if err := actor.RequireLinked(); err != nil {
		return err
	}
	role, member := p.RoleOf(actor.Person, belongs)
	if !member {
		return fmt.Errorf("%w: %q in %q", ErrNotMember, actor.Person, p.Name)
	}
	if role.rank() < required.rank() {
		return &RoleError{Project: p.Name, Person: actor.Person, Required: required}
	}
	return nil
}

// RequireAdmin admits the admins of the project, and on an open project only the local person, who alone may turn it into a governed one.
func (p *Project) RequireAdmin(actor authz.Actor, belongs InOrganisation) error {
	if !p.Governed() && actor.Linked() && !actor.IsLocal() {
		return &RoleError{Project: p.Name, Person: actor.Person, Required: RoleAdmin}
	}
	return p.Require(actor, RoleAdmin, belongs)
}

// RoleOf returns the highest role a person holds in the project, on their own or through an organisation, and whether they hold one.
func (p *Project) RoleOf(person string, belongs InOrganisation) (Role, bool) {
	var best Role
	member := false
	for _, entry := range p.Members {
		if !entry.covers(person, belongs) {
			continue
		}
		if !member || entry.Role.rank() > best.rank() {
			best = entry.Role
		}
		member = true
	}
	return best, member
}

func (m Member) covers(person string, belongs InOrganisation) bool {
	if m.Member == person {
		return true
	}
	org, isOrg := organisation.OfOwner(m.Member)
	return isOrg && belongs(org, person)
}

// AddMember adds a person or an organisation with a role. The first member of an open project is the linked actor, as its admin.
func (p *Project) AddMember(member string, role Role, actor authz.Actor, now time.Time) error {
	if err := role.Require(); err != nil {
		return err
	}
	if !p.Governed() && actor.Linked() {
		p.enrol(actor.Person, RoleAdmin, actor, now)
		if member == actor.Person {
			return nil
		}
	}
	if p.memberIndex(member) >= 0 {
		return fmt.Errorf("%w: %q in %q", ErrMemberListed, member, p.Name)
	}
	p.enrol(member, role, actor, now)
	return nil
}

func (p *Project) enrol(member string, role Role, actor authz.Actor, now time.Time) {
	p.Members = append(p.Members, Member{Member: member, Role: role})
	p.record(now, actor, ActionMemberAdded, member, role)
}

// RemoveMember removes a person or an organisation, along with the connections of the project that the organisation owns. The last admin cannot be removed.
func (p *Project) RemoveMember(member string, ownerOf func(connection string) string, actor authz.Actor, now time.Time) error {
	idx := p.memberIndex(member)
	if idx < 0 {
		return fmt.Errorf("%w: %q in %q", ErrMemberUnknown, member, p.Name)
	}
	if p.lastAdmin(idx) {
		return fmt.Errorf("%w: %q", ErrLastOwner, p.Name)
	}
	p.Members = slices.Delete(p.Members, idx, idx+1)
	if _, isOrg := organisation.OfOwner(member); isOrg {
		p.Connections = slices.DeleteFunc(p.Connections, func(connection string) bool { return ownerOf(connection) == member })
	}
	p.record(now, actor, ActionMemberRemoved, member, "")
	return nil
}

// SetMemberRole changes the role of a member. The last admin cannot be demoted.
func (p *Project) SetMemberRole(member string, role Role, actor authz.Actor, now time.Time) error {
	if err := role.Require(); err != nil {
		return err
	}
	idx := p.memberIndex(member)
	if idx < 0 {
		return fmt.Errorf("%w: %q in %q", ErrMemberUnknown, member, p.Name)
	}
	if role != RoleAdmin && p.lastAdmin(idx) {
		return fmt.Errorf("%w: %q", ErrLastOwner, p.Name)
	}
	p.Members[idx].Role = role
	p.record(now, actor, ActionMemberRole, member, role)
	return nil
}

func (p *Project) memberIndex(member string) int {
	return slices.IndexFunc(p.Members, func(entry Member) bool { return entry.Member == member })
}

func (p *Project) lastAdmin(idx int) bool {
	if p.Members[idx].Role != RoleAdmin {
		return false
	}
	return !slices.ContainsFunc(slices.Concat(p.Members[:idx], p.Members[idx+1:]), func(entry Member) bool { return entry.Role == RoleAdmin })
}
