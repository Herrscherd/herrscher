package skilllibrary

import (
	"context"
	"errors"
	"io/fs"
	"slices"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/skills"
)

// Needs is what the desk asks of the rest of the host.
type Needs struct {
	Library *Library
	Circles Circles
	Uses    Uses
	Agents  Agents
}

// Desk serves the skill library to one actor at a time: it applies the rights of the actor and hides from anyone but the local operator that a record is damaged.
type Desk struct {
	needs Needs
}

// NewDesk returns the desk of the library in needs.
func NewDesk(needs Needs) *Desk {
	return &Desk{needs: needs}
}

// Written is a skill as a change left it, with what the check of its content noticed.
type Written struct {
	Skill    Skill
	Findings []skills.Finding
}

// Listed is one skill the actor can read, with the description its current version gives. Unreadable says that this version or its SKILL.md body could not be read, so that its numbers are unknown.
type Listed struct {
	Skill       Skill
	Description string
	OpenTokens  int
	Unreadable  bool
}

// Listing is the part of the library the actor can read. Damaged names the skills whose record is unreadable, and Uses the sets that cite each skill, both for the local operator only.
type Listing struct {
	Skills  []Listed
	Damaged []string
	Uses    map[string][]SkillUse
}

func (d *Desk) rightsOf(actor authz.Actor) rights {
	return rights{circles: d.needs.Circles, actor: actor}
}

func veiled(actor authz.Actor, err error) error {
	var partial *PartialAcceptanceError
	if actor.IsLocal() || errors.Is(err, ErrSkillExists) || errors.As(err, &partial) {
		return err
	}
	var corrupt *CorruptError
	if errors.As(err, &corrupt) {
		return ErrUnknownSkill
	}
	return err
}

// Permits returns the permit for creating a skill the actor may write, and the permit for changing a skill the actor may read and write.
func (d *Desk) Permits(actor authz.Actor) (Permit, Permit) {
	r := d.rightsOf(actor)
	return r.create, r.change
}

// Reads reports whether the actor can read the skills of owner.
func (d *Desk) Reads(actor authz.Actor, owner Owner) bool {
	return d.rightsOf(actor).reads(owner)
}

// Skill returns the skill name, or an error wrapping ErrUnknownSkill when the actor cannot read it.
func (d *Desk) Skill(actor authz.Actor, name string) (Skill, error) {
	found, err := d.needs.Library.Get(name)
	if err != nil {
		return Skill{}, veiled(actor, err)
	}
	if err := d.rightsOf(actor).read(found); err != nil {
		return Skill{}, err
	}
	return found, nil
}

// Open returns the skill name with the content of its current version, which the caller closes.
func (d *Desk) Open(actor authz.Actor, name string) (Skill, *Content, error) {
	found, err := d.Skill(actor, name)
	if err != nil {
		return Skill{}, nil, err
	}
	content, err := d.needs.Library.OpenVersion(name, found.Current().Number)
	if err != nil {
		return Skill{}, nil, veiled(actor, err)
	}
	return found, content, nil
}

// List returns every skill the actor can read.
func (d *Desk) List(actor authz.Actor) (Listing, error) {
	found, err := d.needs.Library.scan()
	if err != nil {
		return Listing{}, err
	}
	var listing Listing
	if actor.IsLocal() {
		listing.Damaged = found.damaged()
		listing.Uses = d.usesByName()
	}
	allowed := d.rightsOf(actor)
	for _, skill := range found.skills {
		if allowed.reads(skill.Owner()) {
			listing.Skills = append(listing.Skills, d.listed(skill))
		}
	}
	return listing, nil
}

// Follows returns the repositories the library follows, which only the local operator may see.
func (d *Desk) Follows(actor authz.Actor) ([]Follow, error) {
	if !actor.IsLocal() {
		return nil, nil
	}
	return d.needs.Library.Follows()
}

func (d *Desk) usesByName() map[string][]SkillUse {
	byName := d.needs.Uses.SkillUsesAll()
	for name := range byName {
		slices.SortFunc(byName[name], compareUses)
	}
	return byName
}

func (d *Desk) listed(skill Skill) Listed {
	content, err := d.needs.Library.OpenVersion(skill.Name(), skill.Current().Number)
	if err != nil {
		return Listed{Skill: skill, Unreadable: true}
	}
	defer func() { obs.LogCleanup(content.Close()) }()
	body, err := skills.BodyOf(content.FS())
	if err != nil {
		return Listed{Skill: skill, Unreadable: true}
	}
	return Listed{Skill: skill, Description: skills.Describe(content.FS()), OpenTokens: skills.BodyTokens(body)}
}

// Create adds the skill of spec to the library, whose first version holds content.
func (d *Desk) Create(ctx context.Context, actor authz.Actor, spec Spec, content fs.FS, note string) (Written, error) {
	author, err := NewAuthor(actor.Person)
	if err != nil {
		return Written{}, err
	}
	created, findings, err := d.needs.Library.Create(ctx, spec, author, content, note, d.rightsOf(actor).create)
	return writtenOr(actor, created, findings, err)
}

// Edit adds a version holding content to the skill name. An expected version of 0 stands for the current one.
func (d *Desk) Edit(ctx context.Context, actor authz.Actor, name string, expected int, content fs.FS, note string) (Written, error) {
	author, err := NewAuthor(actor.Person)
	if err != nil {
		return Written{}, err
	}
	if expected == 0 {
		if expected, err = d.currentVersion(name); err != nil {
			return Written{}, veiled(actor, err)
		}
	}
	edited, findings, err := d.needs.Library.AddVersion(ctx, name, expected, author, content, note, d.rightsOf(actor).change)
	return writtenOr(actor, edited, findings, err)
}

// Revert adds a version to the skill name that copies its version number.
func (d *Desk) Revert(ctx context.Context, actor authz.Actor, name string, number int, note string) (Written, error) {
	author, err := NewAuthor(actor.Person)
	if err != nil {
		return Written{}, err
	}
	expected, err := d.currentVersion(name)
	if err != nil {
		return Written{}, veiled(actor, err)
	}
	reverted, findings, err := d.needs.Library.Revert(ctx, name, number, expected, author, note, d.rightsOf(actor).change)
	return writtenOr(actor, reverted, findings, err)
}

// Share gives the skill name to owner, when the actor can write both the skill and what owner holds.
func (d *Desk) Share(ctx context.Context, actor authz.Actor, name string, owner Owner) (Skill, error) {
	shared, err := d.needs.Library.ChangeOwner(ctx, name, owner, d.rightsOf(actor).giveTo(owner))
	if err != nil {
		return Skill{}, veiled(actor, err)
	}
	return shared, nil
}

func (d *Desk) currentVersion(name string) (int, error) {
	found, err := d.needs.Library.Get(name)
	if err != nil {
		return 0, err
	}
	return found.Current().Number, nil
}

func writtenOr(actor authz.Actor, skill Skill, findings []skills.Finding, err error) (Written, error) {
	if err != nil {
		return Written{}, veiled(actor, err)
	}
	return Written{Skill: skill, Findings: findings}, nil
}
