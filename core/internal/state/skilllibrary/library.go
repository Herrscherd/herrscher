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

// List returns every skill of the library sorted by name, and fails with a CorruptError on the first unreadable record.
func (l *Library) List() ([]Skill, error) {
	var found []Skill
	err := withRoot(l.dir, func(root *os.Root) error {
		entries, err := fs.ReadDir(root.FS(), ".")
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if !entry.IsDir() || strings.HasPrefix(entry.Name(), ".") {
				continue
			}
			rec, err := loadRecord(root, entry.Name())
			if errors.Is(err, ErrUnknownSkill) {
				continue
			}
			if err != nil {
				return err
			}
			found = append(found, rec.skill())
		}
		return nil
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return found, err
}

// Get returns the skill called name, or an error wrapping ErrUnknownSkill.
func (l *Library) Get(name string) (Skill, error) {
	if err := checkName(name); err != nil {
		return Skill{}, err
	}
	var rec record
	err := withRoot(l.dir, func(root *os.Root) (err error) {
		rec, err = loadRecord(root, name)
		return err
	})
	if errors.Is(err, fs.ErrNotExist) {
		return Skill{}, fmt.Errorf("%s: %w", name, ErrUnknownSkill)
	}
	if err != nil {
		return Skill{}, err
	}
	return rec.skill(), nil
}

// Create adds a skill whose first version is content, written by by, and fails with ErrSkillExists when the name is taken.
func (l *Library) Create(ctx context.Context, spec Spec, by Author, content fs.FS, note string) (Skill, error) {
	if err := spec.check(); err != nil {
		return Skill{}, err
	}
	if err := by.check(); err != nil {
		return Skill{}, err
	}
	ins, err := inspect(content)
	if err != nil {
		return Skill{}, err
	}
	var created record
	err = l.mutate(ctx, func(root *os.Root) error {
		_, err := loadRecord(root, spec.Name)
		switch {
		case err == nil:
			return fmt.Errorf("%s: %w", spec.Name, ErrSkillExists)
		case !errors.Is(err, ErrUnknownSkill):
			return err
		}
		if err := root.MkdirAll(spec.Name, dirMode); err != nil {
			return err
		}
		if err := writeVersion(root, spec.Name, 1, content, ins); err != nil {
			return err
		}
		created = record{
			Name:     spec.Name,
			Owner:    spec.Owner,
			Source:   spec.Source,
			Versions: []Version{l.newVersion(1, by, ins.digest, note, 0)},
		}
		return writeRecord(root, created)
	})
	if err != nil {
		return Skill{}, err
	}
	return created.skill(), nil
}

// AddVersion appends content as the next version of the skill. It refuses a skill that is not at version expected, and returns ErrSameContent when content equals the current version.
func (l *Library) AddVersion(ctx context.Context, name string, expected int, by Author, content fs.FS, note string) (Version, error) {
	if err := checkName(name); err != nil {
		return Version{}, err
	}
	if err := by.check(); err != nil {
		return Version{}, err
	}
	ins, err := inspect(content)
	if err != nil {
		return Version{}, err
	}
	var added Version
	err = l.mutate(ctx, func(root *os.Root) error {
		rec, err := loadRecord(root, name)
		if err != nil {
			return err
		}
		if rec.Source == SourcePlugin {
			return fmt.Errorf("%s: %w", name, ErrReadOnly)
		}
		current := rec.current()
		if expected != current.Number {
			return &VersionMovedError{Skill: name, Expected: expected, Current: current.Number}
		}
		if ins.digest == current.Digest {
			return ErrSameContent
		}
		number := current.Number + 1
		if err := writeVersion(root, name, number, content, ins); err != nil {
			return err
		}
		added = l.newVersion(number, by, ins.digest, note, 0)
		rec.Versions = append(rec.Versions, added)
		return writeRecord(root, rec)
	})
	if err != nil {
		return Version{}, err
	}
	return added, nil
}

// Revert makes a new current version whose content is version to, and records to as its origin. It follows the same refusals as AddVersion.
func (l *Library) Revert(ctx context.Context, name string, to, expected int, by Author, note string) (Version, error) {
	if err := checkName(name); err != nil {
		return Version{}, err
	}
	if err := by.check(); err != nil {
		return Version{}, err
	}
	var added Version
	err := l.mutate(ctx, func(root *os.Root) error {
		rec, err := loadRecord(root, name)
		if err != nil {
			return err
		}
		if rec.Source == SourcePlugin {
			return fmt.Errorf("%s: %w", name, ErrReadOnly)
		}
		current := rec.current()
		if expected != current.Number {
			return &VersionMovedError{Skill: name, Expected: expected, Current: current.Number}
		}
		origin, ok := rec.version(to)
		if !ok {
			return fmt.Errorf("%s version %d: %w", name, to, ErrUnknownVersion)
		}
		if origin.Digest == current.Digest {
			return ErrSameContent
		}
		number := current.Number + 1
		ins, err := copyVersion(root, name, to, number)
		if err != nil {
			return err
		}
		added = l.newVersion(number, by, ins.digest, note, to)
		rec.Versions = append(rec.Versions, added)
		return writeRecord(root, rec)
	})
	if err != nil {
		return Version{}, err
	}
	return added, nil
}

// OpenVersion opens the content of version number of the skill read-only, until its Close.
func (l *Library) OpenVersion(name string, number int) (*Content, error) {
	if err := checkName(name); err != nil {
		return nil, err
	}
	var content *os.Root
	err := withRoot(l.dir, func(root *os.Root) (err error) {
		rec, err := loadRecord(root, name)
		if err != nil {
			return err
		}
		if _, ok := rec.version(number); !ok {
			return fmt.Errorf("%s version %d: %w", name, number, ErrUnknownVersion)
		}
		content, err = root.OpenRoot(versionPath(name, number))
		return err
	})
	if errors.Is(err, fs.ErrNotExist) {
		return nil, fmt.Errorf("%s: %w", name, ErrUnknownSkill)
	}
	if err != nil {
		return nil, err
	}
	return &Content{root: content}, nil
}

func (l *Library) newVersion(number int, by Author, digest, note string, origin int) Version {
	return Version{Number: number, Author: by, At: l.now().UTC(), Digest: digest, Note: note, Origin: origin}
}
