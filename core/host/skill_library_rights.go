package host

import (
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/organisation"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/skilllibrary"
)

func skillVisibleTo(store *state.State, actor authz.Actor, owner skilllibrary.Owner) error {
	if !actor.Linked() {
		return skilllibrary.ErrUnknownSkill
	}
	switch owner.Kind() {
	case skilllibrary.OwnerPerson:
		return hiddenUnless(owner.ID() == actor.Person)
	case skilllibrary.OwnerProject:
		name, ok := store.ProjectNameByID(owner.ID())
		if !ok {
			return skilllibrary.ErrUnknownSkill
		}
		return hiddenUnless(store.RequireProjectRole(name, actor, projects.RoleRead) == nil)
	case skilllibrary.OwnerOrg:
		return hiddenUnless(store.RequireOrgRole(owner.ID(), actor.Person, organisation.RoleMember) == nil)
	}
	return skilllibrary.ErrUnknownSkill
}

func hiddenUnless(allowed bool) error {
	if allowed {
		return nil
	}
	return skilllibrary.ErrUnknownSkill
}

func skillWritableBy(store *state.State, actor authz.Actor, owner skilllibrary.Owner) error {
	if !actor.Linked() {
		return skilllibrary.ErrDenied
	}
	switch owner.Kind() {
	case skilllibrary.OwnerPerson:
		return deniedUnless(owner.ID() == actor.Person)
	case skilllibrary.OwnerProject:
		name, ok := store.ProjectNameByID(owner.ID())
		if !ok {
			return skilllibrary.ErrDenied
		}
		return deniedUnless(store.RequireProjectRole(name, actor, projects.RoleWrite) == nil)
	case skilllibrary.OwnerOrg:
		return deniedUnless(store.RequireOrgRole(owner.ID(), actor.Person, organisation.RoleAdmin) == nil)
	}
	return skilllibrary.ErrDenied
}

func deniedUnless(allowed bool) error {
	if allowed {
		return nil
	}
	return skilllibrary.ErrDenied
}

func skillPermit(store *state.State, actor authz.Actor, target *skilllibrary.Owner) skilllibrary.Permit {
	return func(current skilllibrary.Skill) error {
		if err := skillVisibleTo(store, actor, current.Owner()); err != nil {
			return err
		}
		if err := skillWritableBy(store, actor, current.Owner()); err != nil {
			return err
		}
		if target == nil {
			return nil
		}
		return skillWritableBy(store, actor, *target)
	}
}

func skillCreatePermit(store *state.State, actor authz.Actor) skilllibrary.Permit {
	return func(target skilllibrary.Skill) error {
		return skillWritableBy(store, actor, target.Owner())
	}
}
