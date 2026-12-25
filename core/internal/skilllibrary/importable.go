package skilllibrary

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/obs"
	"github.com/Herrscherd/herrscher/core/skills"
)

// Sentinel errors of the search of a skill to import, matched with errors.Is.
var (
	ErrNotImportable       = errors.New("no root holds a skill with this name")
	ErrAmbiguousImportable = errors.New("several roots hold a skill with this name")
)

// Importable is a skill directory found under a root, ready to be compared with the library or imported.
type Importable struct {
	Name    string
	Root    string
	Dir     string
	Shipped bool
	link    bool
}

// ImportState says how an importable skill stands beside the library.
type ImportState uint8

// The standings of an importable skill. ImportTaken covers a name held by a skill the actor cannot read.
const (
	ImportAbsent ImportState = iota + 1
	ImportSame
	ImportOlder
	ImportDiverged
	ImportTaken
)

// UnreadableSourceError reports a directory that a skill could not be read from.
type UnreadableSourceError struct {
	Dir string
	Err error
}

func (e *UnreadableSourceError) Error() string {
	return fmt.Sprintf("%s: %v", e.Dir, e.Err)
}

func (e *UnreadableSourceError) Unwrap() error {
	return e.Err
}

// IsLink reports whether the importable skill is a symbolic link, which is never imported.
func (i Importable) IsLink() bool {
	return i.link
}

// ImportablesIn returns the skill directories at the top of root: a visible folder holding a regular SKILL.md. A symbolic link is returned too, so that its refusal can be said.
func ImportablesIn(root string) ([]Importable, error) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, err
	}
	shipped := skills.ShippedNames(root)
	var found []Importable
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		dir := filepath.Join(root, entry.Name())
		link := entry.Type()&fs.ModeSymlink != 0
		if !link && (!entry.IsDir() || !holdsMarkdown(dir)) {
			continue
		}
		found = append(found, Importable{Name: entry.Name(), Root: root, Dir: dir, Shipped: shipped[entry.Name()], link: link})
	}
	return found, nil
}

// FindImportable returns the one skill directory called name under roots. A root that cannot be read holds nothing.
func FindImportable(roots []string, name string) (Importable, error) {
	var matches []Importable
	for _, root := range roots {
		found, err := ImportablesIn(root)
		if err != nil {
			continue
		}
		for _, candidate := range found {
			if candidate.Name == name {
				matches = append(matches, candidate)
			}
		}
	}
	switch len(matches) {
	case 0:
		return Importable{}, ErrNotImportable
	case 1:
		return matches[0], nil
	}
	return Importable{}, ErrAmbiguousImportable
}

func holdsMarkdown(dir string) bool {
	info, err := os.Lstat(filepath.Join(dir, MarkdownFile))
	return err == nil && info.Mode().IsRegular()
}

// Compare says how the importable skill stands beside the library, or why its directory cannot be read.
func (d *Desk) Compare(actor authz.Actor, candidate Importable) (ImportState, error) {
	if candidate.link {
		return 0, ErrSymlink
	}
	root, err := os.OpenRoot(candidate.Dir)
	if err != nil {
		return 0, err
	}
	defer func() { obs.LogCleanup(root.Close()) }()
	inspected, err := Inspect(candidate.Name, root.FS())
	if err != nil {
		return 0, err
	}
	return d.standingAgainst(actor, candidate.Name, inspected.Digest), nil
}

func (d *Desk) standingAgainst(actor authz.Actor, name, digest string) ImportState {
	held, err := d.needs.Library.Get(name)
	if errors.Is(err, ErrUnknownSkill) {
		return ImportAbsent
	}
	if err != nil || !d.Reads(actor, held.Owner()) {
		return ImportTaken
	}
	if held.Current().Digest == digest {
		return ImportSame
	}
	for _, version := range held.Versions() {
		if version.Digest == digest {
			return ImportOlder
		}
	}
	return ImportDiverged
}

// Import copies the importable skill into the library for owner.
func (d *Desk) Import(ctx context.Context, actor authz.Actor, candidate Importable, owner Owner, note string) (Written, error) {
	if candidate.link {
		return Written{}, ErrSymlink
	}
	root, err := os.OpenRoot(candidate.Dir)
	if err != nil {
		return Written{}, &UnreadableSourceError{Dir: candidate.Dir, Err: err}
	}
	defer func() { obs.LogCleanup(root.Close()) }()
	return d.Create(ctx, actor, Spec{Name: candidate.Name, Owner: owner, Source: SourceImported}, root.FS(), note)
}
