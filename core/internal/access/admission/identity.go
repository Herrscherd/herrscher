package admission

import (
	"context"
	"strings"

	"github.com/Herrscherd/herrscher/core/internal/authz"
)

// Identified returns principal, after linking to the local person the identity that a gateway declares as its owner.
func (g *Gate) Identified(principal authz.Principal) authz.Principal {
	if !actsForSomeone(principal) || !g.DeclaresOwner(principal.ID) {
		return principal
	}
	if _, linked := g.People.Linked(principal.ID); linked {
		return principal
	}
	if err := g.People.LinkOwner(principal.ID); err != nil {
		g.LinkFailed(principal.ID, err)
	}
	return principal
}

func actsForSomeone(principal authz.Principal) bool {
	return principal.ID != "" && principal.Session == "" && principal.ID != authz.LocalPrincipal
}

// HolderOf returns the role a caller acts with: its own, or the higher one its groups give when it is linked to nobody.
func (g *Gate) HolderOf(principal authz.Principal) (authz.Holder, error) {
	if g.isDeclaredOwner(principal) {
		return authz.Human(authz.RoleOwner), nil
	}
	if principal.Session != "" && g.People.Guest(principal.Session) {
		return authz.Human(authz.RoleViewer), nil
	}
	assignments, err := g.People.Assignments()
	if err != nil {
		return authz.Holder{}, err
	}
	held := authz.HolderOf(principal, assignments)
	mapped, found, err := g.mappedRole(principal)
	if err != nil {
		return authz.Holder{}, err
	}
	if found {
		return authz.Highest(held, mapped), nil
	}
	return held, nil
}

func (g *Gate) isDeclaredOwner(principal authz.Principal) bool {
	if principal.ID == "" || principal.Session != "" || !g.DeclaresOwner(principal.ID) {
		return false
	}
	person, linked := g.People.Linked(principal.ID)
	return linked && person == authz.LocalPersonID
}

func (g *Gate) mappedRole(principal authz.Principal) (authz.Role, bool, error) {
	if principal.ID == "" || principal.Session != "" || len(principal.Groups) == 0 {
		return authz.RoleNone, false, nil
	}
	if _, linked := g.People.Linked(principal.ID); linked {
		return authz.RoleNone, false, nil
	}
	mappings, err := g.People.Mappings()
	if err != nil {
		return authz.RoleNone, false, err
	}
	role, found := authz.MappedRole(principal.Groups, mappings)
	return role, found, nil
}

func (g *Gate) actsThroughMapping(principal authz.Principal) (bool, error) {
	_, mapped, err := g.mappedRole(principal)
	return mapped, err
}

// Unlinked reports whether a caller acts for no person, holds no role by its groups, and must be linked first.
func (g *Gate) Unlinked(principal authz.Principal) (bool, error) {
	if !actsForSomeone(principal) {
		return false, nil
	}
	if _, linked := g.People.Linked(principal.ID); linked {
		return false, nil
	}
	mapped, err := g.actsThroughMapping(principal)
	if err != nil || mapped {
		return false, err
	}
	if !strings.HasPrefix(principal.ID, authz.DevicePrefix) {
		return true, nil
	}
	assignments, err := g.People.Assignments()
	return err == nil && authz.HoldsHumanAssignment(assignments), err
}

// Guest reports whether a caller acts for no person, but was recognised by the chat it writes from.
func (g *Gate) Guest(principal authz.Principal) (bool, error) {
	unlinked, err := g.Unlinked(principal)
	return unlinked && !principal.OnlyClaimed(), err
}

// GuestMayReach reports whether a session may be used by someone linked to no person.
func (g *Gate) GuestMayReach(session string) bool {
	return personlessMayReach(g.People.OwnerOf(session))
}

func personlessMayReach(person string) bool {
	return person == "" || person == authz.LocalPersonID
}

// Speaker judges someone who writes in a chat for the command line args. It reports whether the person is a guest, whom no role is asked of.
func (g *Gate) Speaker(ctx context.Context, args []string) (bool, error) {
	principal := g.Identified(authz.PrincipalFrom(ctx))
	if principal.ID == "" {
		return false, nil
	}
	guest, err := g.Guest(principal)
	if err != nil || guest {
		return guest, err
	}
	_, err = g.Authorize(ctx, args)
	return false, err
}
