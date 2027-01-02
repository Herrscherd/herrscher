// Package skilllibrary keeps the skill library on disk: one directory per skill, a record that alone says which versions exist, and the content of each version beside it.
package skilllibrary

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/skills"
)

// Library is the skill library kept in one directory. Opening it touches no disk; the first write creates the directory.
type Library struct {
	dir string
	now func() time.Time
}

// Open returns the library kept in dir, which stamps every version with now; a nil now reads the system clock.
func Open(dir string, now func() time.Time) *Library {
	if now == nil {
		now = time.Now
	}
	return &Library{dir: dir, now: now}
}

// List returns the readable skills sorted by name, and joins a CorruptError for each unreadable record.
func (l *Library) List() ([]Skill, error) {
	listed, err := l.scan()
	if err != nil {
		return nil, err
	}
	return listed.skills, listed.recordErr()
}

type recordFailure struct {
	name string
	err  error
}

type listing struct {
	skills   []Skill
	failures []recordFailure
}

func (s listing) recordErr() error {
	errs := make([]error, 0, len(s.failures))
	for _, failure := range s.failures {
		errs = append(errs, failure.err)
	}
	return errors.Join(errs...)
}

func (s listing) damaged() []string {
	names := make([]string, 0, len(s.failures))
	for _, failure := range s.failures {
		names = append(names, failure.name)
	}
	return names
}

func (l *Library) scan() (listing, error) {
	var listed listing
	err := withRoot(l.dir, func(root *os.Root) error {
		entries, err := fs.ReadDir(root.FS(), ".")
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if strings.HasPrefix(entry.Name(), ".") || !isSkillEntry(entry) {
				continue
			}
			rec, loadErr := loadRecord(root, entry.Name())
			switch {
			case errors.Is(loadErr, ErrUnknownSkill):
			case loadErr != nil:
				listed.failures = append(listed.failures, recordFailure{name: entry.Name(), err: loadErr})
			default:
				listed.skills = append(listed.skills, rec.skill())
			}
		}
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return listing{}, nil
	}
	return listed, err
}

func isSkillEntry(entry fs.DirEntry) bool {
	return entry.IsDir() || entry.Type()&fs.ModeSymlink != 0
}

// Get returns the skill called name, or an error wrapping ErrUnknownSkill.
func (l *Library) Get(name string) (Skill, error) {
	if err := checkName(name); err != nil {
		return Skill{}, err
	}
	var rec record
	err := withRoot(l.dir, func(root *os.Root) error {
		var loadErr error
		rec, loadErr = loadRecord(root, name)
		return loadErr
	})
	if errors.Is(err, fs.ErrNotExist) {
		return Skill{}, fmt.Errorf("%s: %w", name, ErrUnknownSkill)
	}
	if err != nil {
		return Skill{}, err
	}
	return rec.skill(), nil
}

// Permit decides whether a write may go on, given the skill as the record holds it under the library lock.
type Permit func(current Skill) error

func (p Permit) allow(current Skill) error {
	if p == nil {
		return nil
	}
	return p(current)
}

type outcome struct {
	skill   Skill
	version Version
	notices []skills.Finding
}

// Create adds a skill whose first version is content, and fails with ErrSkillExists when the name is taken. The permit sees the skill as it is about to be recorded, under the library lock.
func (l *Library) Create(ctx context.Context, spec Spec, author Author, content fs.FS, note string, permit Permit) (Skill, []skills.Finding, error) {
	if err := spec.check(); err != nil {
		return Skill{}, nil, err
	}
	if err := author.check(); err != nil {
		return Skill{}, nil, err
	}
	if err := checkNote(note); err != nil {
		return Skill{}, nil, err
	}
	var out outcome
	if err := l.mutate(ctx, l.createChange(ctx, spec, author, content, note, permit, &out)); err != nil {
		return Skill{}, nil, err
	}
	return out.skill, out.notices, nil
}

func (l *Library) createChange(ctx context.Context, spec Spec, author Author, content fs.FS, note string, permit Permit, out *outcome) func(root *os.Root) error {
	return func(root *os.Root) error {
		_, loadErr := loadRecord(root, spec.Name)
		switch {
		case loadErr == nil:
			return fmt.Errorf("%s: %w", spec.Name, ErrSkillExists)
		case errors.As(loadErr, new(*CorruptError)):
			return fmt.Errorf("%s: %w: %w", spec.Name, ErrSkillExists, loadErr)
		case !errors.Is(loadErr, ErrUnknownSkill):
			return loadErr
		}
		if refusal := permit.allow(Skill{name: spec.Name, owner: spec.Owner, source: spec.Source}); refusal != nil {
			return refusal
		}
		ins, err := writeVersion(ctx, root, spec.Name, 1, content, acceptAny)
		if err != nil {
			return err
		}
		rec := record{
			Name:       spec.Name,
			Owner:      spec.Owner,
			Source:     spec.Source,
			EverShared: spec.Owner.shared(),
			Versions:   []Version{l.newVersion(1, author, ins.digest, note, 0)},
		}
		if err := writeRecord(root, rec); err != nil {
			return err
		}
		out.skill = rec.skill()
		out.notices = ins.notices
		return nil
	}
}

// AddVersion appends content as the next version of the skill, refuses a skill that is not at version expected, and returns the skill as written.
func (l *Library) AddVersion(ctx context.Context, name string, expected int, author Author, content fs.FS, note string, permit Permit) (Skill, []skills.Finding, error) {
	if err := checkName(name); err != nil {
		return Skill{}, nil, err
	}
	if err := author.check(); err != nil {
		return Skill{}, nil, err
	}
	if err := checkNote(note); err != nil {
		return Skill{}, nil, err
	}
	var out outcome
	if err := l.mutate(ctx, l.addChange(ctx, name, expected, author, content, note, permit, &out)); err != nil {
		return Skill{}, nil, err
	}
	return out.skill, out.notices, nil
}

func (l *Library) addChange(ctx context.Context, name string, expected int, author Author, content fs.FS, note string, permit Permit, out *outcome) func(root *os.Root) error {
	return func(root *os.Root) error {
		rec, err := loadRecord(root, name)
		if err != nil {
			return err
		}
		if refusal := permit.allow(rec.skill()); refusal != nil {
			return refusal
		}
		if rec.Source == SourcePlugin {
			return fmt.Errorf("%s: %w", name, ErrReadOnly)
		}
		current := rec.current()
		if expected != current.Number {
			return &VersionMovedError{Skill: name, Expected: expected, Current: current.Number}
		}
		number := current.Number + 1
		ins, err := writeVersion(ctx, root, name, number, content, func(ins inspection) error {
			if ins.digest == current.Digest {
				return ErrSameContent
			}
			return nil
		})
		if err != nil {
			return err
		}
		out.version = l.newVersion(number, author, ins.digest, note, 0)
		out.notices = ins.notices
		rec.Versions = append(rec.Versions, out.version)
		out.skill = rec.skill()
		return writeRecord(root, rec)
	}
}

// Revert makes a new current version holding the content of version number version, and returns the skill as written.
func (l *Library) Revert(ctx context.Context, name string, version, expected int, author Author, note string, permit Permit) (Skill, []skills.Finding, error) {
	if err := checkName(name); err != nil {
		return Skill{}, nil, err
	}
	if err := author.check(); err != nil {
		return Skill{}, nil, err
	}
	if err := checkNote(note); err != nil {
		return Skill{}, nil, err
	}
	var out outcome
	if err := l.mutate(ctx, l.revertChange(ctx, name, version, expected, author, note, permit, &out)); err != nil {
		return Skill{}, nil, err
	}
	return out.skill, out.notices, nil
}

func (l *Library) revertChange(ctx context.Context, name string, version, expected int, author Author, note string, permit Permit, out *outcome) func(root *os.Root) error {
	return func(root *os.Root) error {
		rec, err := loadRecord(root, name)
		if err != nil {
			return err
		}
		if refusal := permit.allow(rec.skill()); refusal != nil {
			return refusal
		}
		origin, err := revertOrigin(rec, name, version, expected)
		if err != nil {
			return err
		}
		number := rec.current().Number + 1
		ins, err := writeRevert(ctx, root, name, version, number, origin)
		if err != nil {
			return err
		}
		out.version = l.newVersion(number, author, ins.digest, note, version)
		out.notices = ins.notices
		rec.Versions = append(rec.Versions, out.version)
		out.skill = rec.skill()
		return writeRecord(root, rec)
	}
}

// ChangeOwner gives the skill to owner without making a version.
func (l *Library) ChangeOwner(ctx context.Context, name string, owner Owner, permit Permit) (Skill, error) {
	if err := checkName(name); err != nil {
		return Skill{}, err
	}
	if _, err := NewOwner(owner.kind, owner.id); err != nil {
		return Skill{}, err
	}
	var out outcome
	if err := l.mutate(ctx, l.ownerChange(name, owner, permit, &out)); err != nil {
		return Skill{}, err
	}
	return out.skill, nil
}

func (l *Library) ownerChange(name string, owner Owner, permit Permit, out *outcome) func(root *os.Root) error {
	return func(root *os.Root) error {
		rec, err := loadRecord(root, name)
		if err != nil {
			return err
		}
		if refusal := permit.allow(rec.skill()); refusal != nil {
			return refusal
		}
		if rec.Source == SourcePlugin {
			return fmt.Errorf("%s: %w", name, ErrReadOnly)
		}
		rec.Owner = owner
		rec.EverShared = rec.EverShared || owner.shared()
		if err := writeRecord(root, rec); err != nil {
			return err
		}
		out.skill = rec.skill()
		return nil
	}
}

func revertOrigin(rec record, name string, version, expected int) (Version, error) {
	if rec.Source == SourcePlugin {
		return Version{}, fmt.Errorf("%s: %w", name, ErrReadOnly)
	}
	current := rec.current()
	if expected != current.Number {
		return Version{}, &VersionMovedError{Skill: name, Expected: expected, Current: current.Number}
	}
	origin, ok := rec.version(version)
	if !ok {
		return Version{}, fmt.Errorf("%s version %d: %w", name, version, ErrUnknownVersion)
	}
	if origin.Digest == current.Digest {
		return Version{}, ErrSameContent
	}
	return origin, nil
}

func writeRevert(ctx context.Context, root *os.Root, name string, version, number int, origin Version) (inspection, error) {
	source, err := openVersion(root, name, version)
	if err != nil {
		return inspection{}, err
	}
	ins, err := writeVersion(ctx, root, name, number, source.FS(), func(ins inspection) error {
		if ins.digest != origin.Digest {
			return &CorruptError{Skill: name, Err: fmt.Errorf("version %d: %w", version, ErrDigestMismatch)}
		}
		return nil
	})
	return ins, errors.Join(err, source.Close())
}

// OpenVersion opens the content of version number of the skill read-only, until its Close.
func (l *Library) OpenVersion(name string, number int) (*Content, error) {
	if err := checkName(name); err != nil {
		return nil, err
	}
	var content *os.Root
	err := withRoot(l.dir, func(root *os.Root) error {
		rec, loadErr := loadRecord(root, name)
		if loadErr != nil {
			return loadErr
		}
		if _, ok := rec.version(number); !ok {
			return fmt.Errorf("%s version %d: %w", name, number, ErrUnknownVersion)
		}
		var openErr error
		content, openErr = openVersion(root, name, number)
		return openErr
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s: %w", name, ErrUnknownSkill)
	}
	if err != nil {
		return nil, err
	}
	return &Content{root: content}, nil
}

func acceptAny(inspection) error {
	return nil
}

func (l *Library) newVersion(number int, author Author, digest, note string, origin int) Version {
	return Version{Number: number, Author: author, At: l.now().UTC(), Digest: digest, Note: note, Origin: origin}
}
