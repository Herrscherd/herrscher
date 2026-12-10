package agent

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher/core/gitenv"
)

const footprintFile = ".herrscher/mcp-footprint.json"

// TrackedFileError reports a provider configuration file that git tracks in the worktree, which is never rewritten.
type TrackedFileError struct {
	Path string
}

func (e *TrackedFileError) Error() string {
	return e.Path + " is tracked by git, refusing to regenerate it"
}

// HandEditedError reports a provider configuration file changed by hand since the last generation, which it would overwrite.
type HandEditedError struct {
	Path string
}

func (e *HandEditedError) Error() string {
	return e.Path + " was edited since the last generation, refusing to overwrite it"
}

// ForeignFileError reports a provider configuration file the worktree holds without any footprint of a generation, so it was not written by Herrscher and is never overwritten.
type ForeignFileError struct {
	Path string
}

func (e *ForeignFileError) Error() string {
	return e.Path + " exists and was not written by Herrscher, remove it or rename it"
}

// FootprintFormatError reports a footprint file that is not in the validated and pending form, which Herrscher refuses rather than migrates.
type FootprintFormatError struct {
	Path string
}

func (e *FootprintFormatError) Error() string {
	return e.Path + " has an incompatible format, remove it to start again"
}

type providerFile struct {
	rel     string
	content []byte
	role    fileRole
}

type fileRole int

const (
	fileGuarded fileRole = iota
	fileMerged
	fileOverwritten
)

// IsTrackedFile reports whether git tracks the file at path, a file outside any git worktree not being tracked.
func IsTrackedFile(ctx context.Context, path string) (bool, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return false, fmt.Errorf("resolve %s: %w", path, err)
	}
	dir, name := filepath.Dir(abs), filepath.Base(abs)
	inside, err := isWorkTree(ctx, dir)
	if err != nil {
		return false, err
	}
	if !inside {
		return false, nil
	}
	out, err := listTracked(ctx, dir)
	if err != nil {
		return false, fmt.Errorf("list tracked files: %w", err)
	}
	return slices.ContainsFunc(strings.Split(string(out), "\x00"), func(listed string) bool {
		return listed != "" && sameTrackedName(listed, name)
	}), nil
}

func listTracked(ctx context.Context, dir string) ([]byte, error) {
	listing := gitenv.CommandIn(ctx, dir, "ls-files", "-z", "--", ".")
	return listing.Output()
}

type footprints struct {
	Validated map[string]string          `json:"validated"`
	Pending   map[string]string          `json:"pending"`
	Merged    map[string]mergedFootprint `json:"merged,omitempty"`
	Settings  *legacySettings            `json:"settings,omitempty"`
}

func newFootprints() footprints {
	return footprints{Validated: make(map[string]string), Pending: make(map[string]string), Merged: make(map[string]mergedFootprint)}
}

func (f footprints) pendingMatches(rel, hash string) bool {
	pending, known := f.Pending[rel]
	return known && pending == hash
}

func checkFootprints(home homeFS, rels []string, accepted map[string]string) error {
	recorded, err := readFootprints(home)
	if err != nil {
		return err
	}
	for _, rel := range rels {
		if err := checkFootprint(home, rel, recorded, accepted); err != nil {
			return err
		}
	}
	return nil
}

func checkFootprint(home homeFS, rel string, recorded footprints, accepted map[string]string) error {
	current, err := home.read(rel)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read %s: %w", rel, err)
	}
	hash := footprintOf(current)
	if answered, consented := accepted[rel]; consented {
		if hash != answered {
			return &HandEditedError{Path: rel}
		}
		return nil
	}
	footprint, known := recorded.Validated[rel]
	if known && hash == footprint || recorded.pendingMatches(rel, hash) {
		return nil
	}
	if !known {
		return &ForeignFileError{Path: rel}
	}
	return &HandEditedError{Path: rel}
}

func readFootprints(home homeFS) (footprints, error) {
	raw, err := home.read(footprintFile)
	if errors.Is(err, fs.ErrNotExist) {
		return newFootprints(), nil
	}
	if err != nil {
		return footprints{}, fmt.Errorf("read %s: %w", footprintFile, err)
	}
	recorded := newFootprints()
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&recorded); err != nil {
		return footprints{}, &FootprintFormatError{Path: footprintFile}
	}
	if _, err := decoder.Token(); !errors.Is(err, io.EOF) {
		return footprints{}, &FootprintFormatError{Path: footprintFile}
	}
	if recorded.Validated == nil {
		recorded.Validated = make(map[string]string)
	}
	if recorded.Pending == nil {
		recorded.Pending = make(map[string]string)
	}
	if recorded.Merged == nil {
		recorded.Merged = make(map[string]mergedFootprint)
	}
	return recorded, nil
}

func writeProviderFiles(home homeFS, files []providerFile, beforeRename func(rel string) error) error {
	for idx := range files {
		if err := writeFootprinted(home, files[idx].rel, files[idx].content, beforeRename); err != nil {
			return err
		}
	}
	return nil
}

func writeFootprinted(home homeFS, rel string, content []byte, beforeRename func(rel string) error) error {
	recorded, err := readFootprints(home)
	if err != nil {
		return err
	}
	recorded.Pending[rel] = footprintOf(content)
	if err := writeFootprints(home, recorded); err != nil {
		return err
	}
	if beforeRename != nil {
		if err := beforeRename(rel); err != nil {
			return err
		}
	}
	if err := writeOwnerOnly(home, rel, content); err != nil {
		delete(recorded.Pending, rel)
		if retireErr := writeFootprints(home, recorded); retireErr != nil {
			return errors.Join(err, retireErr)
		}
		return err
	}
	recorded.Validated[rel] = recorded.Pending[rel]
	delete(recorded.Pending, rel)
	return writeFootprints(home, recorded)
}

func writeFootprints(home homeFS, recorded footprints) error {
	raw, err := encodeJSON(recorded)
	if err != nil {
		return fmt.Errorf("render %s: %w", footprintFile, err)
	}
	return writeOwnerOnly(home, footprintFile, raw)
}

func footprintOf(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}
