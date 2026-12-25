package skilllibrary

import "github.com/Herrscherd/herrscher/core/internal/authz"

// Circles says what a person may do in the projects and organisations that own skills.
type Circles interface {
	Reads(actor authz.Actor, owner Owner) bool
	Writes(actor authz.Actor, owner Owner) bool
}

type rights struct {
	circles Circles
	actor   authz.Actor
}

func (r rights) reads(owner Owner) bool {
	if owner.Kind() == OwnerPerson {
		return r.isActor(owner)
	}
	return r.actor.Linked() && r.circles.Reads(r.actor, owner)
}

func (r rights) writes(owner Owner) bool {
	if owner.Kind() == OwnerPerson {
		return r.isActor(owner)
	}
	return r.actor.Linked() && r.circles.Writes(r.actor, owner)
}

func (r rights) isActor(owner Owner) bool {
	return r.actor.Linked() && owner.ID() == r.actor.Person
}

func (r rights) read(current Skill) error {
	if !r.reads(current.Owner()) {
		return ErrUnknownSkill
	}
	return nil
}

func (r rights) create(target Skill) error {
	if !r.writes(target.Owner()) {
		return ErrDenied
	}
	return nil
}

func (r rights) change(current Skill) error {
	if err := r.read(current); err != nil {
		return err
	}
	return r.create(current)
}

func (r rights) giveTo(target Owner) Permit {
	return func(current Skill) error {
		if err := r.change(current); err != nil {
			return err
		}
		if !r.writes(target) {
			return ErrDenied
		}
		return nil
	}
}
