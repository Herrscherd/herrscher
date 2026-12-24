// Package organisation holds the people the daemon acts for and the organisations they own connections with: who may act in an organisation, how one joins and leaves it, and what its members spent.
package organisation

import (
	"slices"
	"strings"
)

// Role is the role a person holds in an organisation. It is not a daemon role: an organisation admin gets no authz role from it.
type Role string

const (
	// RoleAdmin may invite people, move connections into the organisation and see its members' usage.
	RoleAdmin Role = "admin"
	// RoleMember may use the connections the organisation owns and see its members.
	RoleMember Role = "member"
)

const roleMemberFrench = "membre"

type roleWord struct {
	word string
	role Role
}

func roleWords() []roleWord {
	return []roleWord{
		{word: string(RoleAdmin), role: RoleAdmin},
		{word: roleMemberFrench, role: RoleMember},
		{word: string(RoleMember), role: RoleMember},
	}
}

// RoleNames lists the words ParseRole accepts.
func RoleNames() []string {
	words := roleWords()
	names := make([]string, 0, len(words))
	for _, entry := range words {
		names = append(names, entry.word)
	}
	return names
}

// ParseRole reads the word of a role, or returns ErrRoleWord.
func ParseRole(word string) (Role, error) {
	for _, entry := range roleWords() {
		if entry.word == word {
			return entry.role, nil
		}
	}
	return "", ErrRoleWord
}

const ownerPrefix = "org:"

// Owner is the owner value a connection of an organisation carries.
func Owner(org string) string {
	return ownerPrefix + org
}

// OfOwner returns the organisation a connection owner names, if it names one.
func OfOwner(owner string) (string, bool) {
	return strings.CutPrefix(owner, ownerPrefix)
}

const separators = " \t\n:"

// ValidName reports whether name can identify a person or an organisation: it has no space, and no colon, which separates the parts of an identity and of an owner.
func ValidName(name string) bool {
	return name != "" && !strings.ContainsAny(name, separators)
}

// Org is an organisation: a set of people who own connections together.
type Org struct {
	Name    string   `json:"name"`
	Members []Member `json:"members,omitempty"`
}

// Member is one person's membership of an organisation.
type Member struct {
	Person string `json:"person"`
	Role   Role   `json:"role"`
}

// Found returns an organisation whose creator is its first admin.
func Found(name, creator string) Org {
	return Org{Name: name, Members: []Member{{Person: creator, Role: RoleAdmin}}}
}

// Clone returns a copy that shares no member with the organisation.
func (o Org) Clone() Org {
	return Org{Name: o.Name, Members: slices.Clone(o.Members)}
}

// RoleOf returns the role a person holds in the organisation, if they are a member.
func (o Org) RoleOf(person string) (Role, bool) {
	for _, member := range o.Members {
		if member.Person == person {
			return member.Role, true
		}
	}
	return "", false
}

// Admins lists the persons who administer the organisation, in the order they joined.
func (o Org) Admins() []string {
	var admins []string
	for _, member := range o.Members {
		if member.Role == RoleAdmin {
			admins = append(admins, member.Person)
		}
	}
	return admins
}

// Require refuses a person who is not a member, or whose role is lower than required.
func (o Org) Require(person string, required Role) error {
	role, member := o.RoleOf(person)
	if !member {
		return o.notMember(person)
	}
	if required == RoleAdmin && role != RoleAdmin {
		return &RefusalError{Cause: ErrRole, Org: o.Name, Person: person, Required: required}
	}
	return nil
}

// MayLeave refuses the departure of a person who is not a member, or of the last admin while other members remain.
func (o Org) MayLeave(person string) error {
	if len(o.Members) == 1 {
		if _, member := o.RoleOf(person); member {
			return nil
		}
	}
	return o.MayRemove(person)
}

// MayRemove refuses the removal of a person who is not a member, or of the last admin.
func (o Org) MayRemove(person string) error {
	if _, member := o.RoleOf(person); !member {
		return o.notMember(person)
	}
	if admins := o.Admins(); len(admins) == 1 && admins[0] == person {
		return &RefusalError{Cause: ErrLastAdmin, Org: o.Name}
	}
	return nil
}

// MayEmpty refuses the departure of the last member while the organisation still owns a connection or holds a skill.
func (o Org) MayEmpty(ownsConnection, holdsSkill bool) error {
	switch {
	case len(o.Members) != 1:
		return nil
	case ownsConnection:
		return &RefusalError{Cause: ErrOwnsConnections, Org: o.Name}
	case holdsSkill:
		return &RefusalError{Cause: ErrOwnsSkills, Org: o.Name}
	}
	return nil
}

// Joined returns the organisation with the person in it and the role they hold: a member keeps the one they have.
func (o Org) Joined(person string, role Role) (Org, Role) {
	if held, member := o.RoleOf(person); member {
		return o, held
	}
	joined := o.Clone()
	joined.Members = append(joined.Members, Member{Person: person, Role: role})
	return joined, role
}

// Without returns the organisation with the person out of it.
func (o Org) Without(person string) Org {
	left := o.Clone()
	left.Members = slices.DeleteFunc(left.Members, func(member Member) bool { return member.Person == person })
	return left
}

func (o Org) notMember(person string) error {
	return &RefusalError{Cause: ErrNotMember, Org: o.Name, Person: person}
}
