package access

import (
	"strings"

	"github.com/Herrscherd/herrscher/core/internal/authz"
)

// Assignment is the role a principal holds, and the name it is shown under.
type Assignment struct {
	Role  string
	Label string
}

// RoleBook keeps the role each principal holds.
type RoleBook interface {
	Assignments() map[string]Assignment
	Assign(principal string, assignment Assignment) error
	Withdraw(principal string) (bool, error)
}

// Roles grants and revokes the roles that people and sessions hold.
type Roles struct {
	book RoleBook
}

// NewRoles returns the roles kept in book.
func NewRoles(book RoleBook) *Roles {
	return &Roles{book: book}
}

// Assignments returns the role each principal holds.
func (r *Roles) Assignments() map[string]Assignment {
	return r.book.Assignments()
}

// Grant gives a role to principal. It reports whether this is the first role a person holds, which makes every other person a viewer.
func (r *Roles) Grant(principal string, assignment Assignment) (bool, error) {
	if err := grantable(principal, assignment.Role); err != nil {
		return false, err
	}
	before, err := r.holders()
	if err != nil {
		return false, err
	}
	err = r.book.Assign(principal, assignment)
	if err != nil {
		return false, err
	}
	return !isSession(principal) && !authz.HoldsHumanAssignment(before), nil
}

// Revoke takes its role from principal. It reports whether no person holds a role any more, which lifts the limits of everyone.
func (r *Roles) Revoke(principal string) (bool, error) {
	held, err := r.book.Withdraw(principal)
	if err != nil {
		return false, err
	}
	if !held {
		return false, refuse(RefusedNotHeld, principal)
	}
	after, err := r.holders()
	if err != nil {
		return false, err
	}
	return !isSession(principal) && !authz.HoldsHumanAssignment(after), nil
}

// HolderNamed returns what the principal of this name holds.
func (r *Roles) HolderNamed(principal string) (authz.Holder, error) {
	holders, err := r.holders()
	if err != nil {
		return authz.Holder{}, err
	}
	return authz.HolderOf(principalNamed(principal), holders), nil
}

func (r *Roles) holders() (map[string]authz.Holder, error) {
	assignments := r.book.Assignments()
	names := make(map[string]string, len(assignments))
	for principal, assignment := range assignments {
		names[principal] = assignment.Role
	}
	return authz.ParseAssignments(names)
}

func grantable(principal, role string) error {
	if principal == "" {
		return refuse(RefusedNoPrincipal, principal)
	}
	if principal == authz.LocalPrincipal {
		return refuse(RefusedLocal, principal)
	}
	if isSession(principal) {
		return grantableToSession(principal, role)
	}
	if role == "" {
		return offer(RefusedNoRole, principal, authz.GrantableRoles())
	}
	parsed, err := authz.ParseRole(role)
	if err != nil || !authz.Grantable(parsed) {
		return offer(RefusedUnknownRole, role, authz.GrantableRoles())
	}
	return nil
}

func grantableToSession(principal, role string) error {
	if role == "" {
		return offer(RefusedNoRole, principal, authz.SessionGrantableHolders())
	}
	holder, err := authz.ParseSessionHolder(role)
	if err != nil || !authz.GrantableToSession(holder) {
		return offer(RefusedSessionRole, principal, authz.SessionGrantableHolders())
	}
	return nil
}

func isSession(principal string) bool {
	return strings.HasPrefix(principal, authz.SessionPrefix)
}

func principalNamed(principal string) authz.Principal {
	if session, ok := strings.CutPrefix(principal, authz.SessionPrefix); ok {
		return authz.SessionPrincipal(session)
	}
	return authz.Principal{ID: principal}
}
