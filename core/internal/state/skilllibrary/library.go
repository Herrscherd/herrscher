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

// Create adds a skill whose first version is content, written by author, and fails with ErrSkillExists when the name is taken.
func (l *Library) Create(ctx context.Context, spec Spec, author Author, content fs.FS, note string) (Skill, error) {
	if err := spec.check(); err != nil {
		return Skill{}, err
	}
	if err := author.check(); err != nil {
		return Skill{}, err
	}
	ins, err := inspect(content)
	if err != nil {
		return Skill{}, err
	}
	var created record
	err = l.mutate(ctx, func(root *os.Root) error {
		_, loadErr := loadRecord(root, spec.Name)
		switch {
		case loadErr == nil:
			return fmt.Errorf("%s: %w", spec.Name, ErrSkillExists)
		case !errors.Is(loadErr, ErrUnknownSkill):
			return loadErr
		}
		if mkErr := root.MkdirAll(spec.Name, dirMode); mkErr != nil {
			return mkErr
		}
		if writeErr := writeVersion(root, spec.Name, 1, content, ins); writeErr != nil {
			return writeErr
		}
		created = record{
			Name:     spec.Name,
			Owner:    spec.Owner,
			Source:   spec.Source,
			Versions: []Version{l.newVersion(1, author, ins.digest, note, 0)},
		}
		return writeRecord(root, created)
	})
	if err != nil {
		return Skill{}, err
	}
	return created.skill(), nil
}

// AddVersion appends content as the next version of the skill. It refuses a skill that is not at version expected, and returns ErrSameContent when content equals the current version.
func (l *Library) AddVersion(ctx context.Context, name string, expected int, author Author, content fs.FS, note string) (Version, error) {
	if err := checkName(name); err != nil {
		return Version{}, err
	}
	if err := author.check(); err != nil {
		return Version{}, err
	}
	ins, err := inspect(content)
	if err != nil {
		return Version{}, err
	}
	var added Version
	err = l.mutate(ctx, func(root *os.Root) error {
		rec, loadErr := loadRecord(root, name)
		if loadErr != nil {
			return loadErr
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
		if writeErr := writeVersion(root, name, number, content, ins); writeErr != nil {
			return writeErr
		}
		added = l.newVersion(number, author, ins.digest, note, 0)
		rec.Versions = append(rec.Versions, added)
		return writeRecord(root, rec)
	})
	if err != nil {
		return Version{}, err
	}
	return added, nil
}

// Revert makes a new current version whose content is version number version, and records that number as its origin. It follows the same refusals as AddVersion.
func (l *Library) Revert(ctx context.Context, name string, version, expected int, author Author, note string) (Version, error) {
	if err := checkName(name); err != nil {
		return Version{}, err
	}
	if err := author.check(); err != nil {
		return Version{}, err
	}
	var added Version
	err := l.mutate(ctx, func(root *os.Root) error {
		rec, loadErr := loadRecord(root, name)
		if loadErr != nil {
			return loadErr
		}
		if rec.Source == SourcePlugin {
			return fmt.Errorf("%s: %w", name, ErrReadOnly)
		}
		current := rec.current()
		if expected != current.Number {
			return &VersionMovedError{Skill: name, Expected: expected, Current: current.Number}
		}
		origin, ok := rec.version(version)
		if !ok {
			return fmt.Errorf("%s version %d: %w", name, version, ErrUnknownVersion)
		}
		if origin.Digest == current.Digest {
			return ErrSameContent
		}
		number := current.Number + 1
		ins, err := copyVersion(root, name, version, number)
		if err != nil {
			return err
		}
		added = l.newVersion(number, author, ins.digest, note, version)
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
	err := withRoot(l.dir, func(root *os.Root) error {
		rec, loadErr := loadRecord(root, name)
		if loadErr != nil {
			return loadErr
		}
		if _, ok := rec.version(number); !ok {
			return fmt.Errorf("%s version %d: %w", name, number, ErrUnknownVersion)
		}
		var openErr error
		content, openErr = root.OpenRoot(versionPath(name, number))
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

func (l *Library) newVersion(number int, author Author, digest, note string, origin int) Version {
	return Version{Number: number, Author: author, At: l.now().UTC(), Digest: digest, Note: note, Origin: origin}
}
