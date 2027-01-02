package skilllibrary

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// Version is one numbered state of a skill's content, written once and never changed.
type Version struct {
	Number     int       `json:"number"`
	Author     Author    `json:"author"`
	At         time.Time `json:"at"`
	Digest     string    `json:"digest"`
	Note       string    `json:"note,omitempty"`
	Origin     int       `json:"origin,omitempty"`
	Proposal   int       `json:"proposal,omitempty"`
	AcceptedBy *Author   `json:"accepted_by,omitempty"`
}

// Skill is a skill of the library as recorded in its skill.json.
type Skill struct {
	name       string
	owner      Owner
	source     Source
	everShared bool
	versions   []Version
}

// Name returns the name of the skill, which is also its directory.
func (s Skill) Name() string {
	return s.name
}

// Owner returns the owner of the skill.
func (s Skill) Owner() Owner {
	return s.owner
}

// Source returns how the skill entered the library.
func (s Skill) Source() Source {
	return s.source
}

// EverShared reports whether the skill has once belonged to a project or an organization, even if it belongs to a person again.
func (s Skill) EverShared() bool {
	return s.everShared
}

// Versions returns a copy of the history of the skill, oldest first.
func (s Skill) Versions() []Version {
	return slices.Clone(s.versions)
}

// Current returns the latest version of the skill, or the zero Version when it has none.
func (s Skill) Current() Version {
	if len(s.versions) == 0 {
		return Version{}
	}
	return s.versions[len(s.versions)-1]
}

// Spec describes a skill to create: its name, its owner and its source.
type Spec struct {
	Name   string
	Owner  Owner
	Source Source
}

func (s Spec) check() error {
	if err := checkName(s.Name); err != nil {
		return err
	}
	if _, err := NewOwner(s.Owner.kind, s.Owner.id); err != nil {
		return err
	}
	if !s.Source.valid() {
		return ErrInvalidSource
	}
	return nil
}

type record struct {
	Name       string    `json:"name"`
	Owner      Owner     `json:"owner"`
	Source     Source    `json:"source"`
	EverShared bool      `json:"ever_shared,omitempty"`
	Versions   []Version `json:"versions"`
}

func (r record) skill() Skill {
	return Skill{name: r.Name, owner: r.Owner, source: r.Source, everShared: r.EverShared, versions: slices.Clone(r.Versions)}
}

func (o Owner) shared() bool {
	return o.kind == OwnerProject || o.kind == OwnerOrg
}

func (r record) check(name string) error {
	if r.Name != name || r.Owner.kind == 0 || !r.Source.valid() || len(r.Versions) == 0 {
		return errRecordShape
	}
	for i, version := range r.Versions {
		if version.Number != i+1 || version.Digest == "" {
			return errRecordShape
		}
	}
	return nil
}

func (r record) current() Version {
	return r.Versions[len(r.Versions)-1]
}

func (r record) version(number int) (Version, bool) {
	if number < 1 || number > len(r.Versions) {
		return Version{}, false
	}
	return r.Versions[number-1], true
}

func checkName(name string) error {
	if name == "" || strings.HasPrefix(name, ".") || strings.ContainsAny(name, `/\`) {
		return fmt.Errorf("%q: %w", name, ErrInvalidName)
	}
	return nil
}
