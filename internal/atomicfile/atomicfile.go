// Package atomicfile replaces a file in one step, so readers never see a partial file.
package atomicfile

import (
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const abandonedAfter = 10 * time.Minute

// Write replaces path with data and sets the mode of the new file to exactly perm, whatever the umask, so an existing file's mode is replaced too.
func Write(path string, data []byte, perm os.FileMode) error {
	staged, err := Stage(path, data, perm)
	if err != nil {
		return err
	}
	return staged.Commit()
}

// Staged is data written beside its target and not yet renamed over it. It keeps the data, so Commit can stage it again when a sweep removed the staging file.
type Staged struct {
	target string
	data   []byte
	perm   os.FileMode
	name   string
	rename func(from, to string) error
}

// Stage writes data beside path, with the mode exactly perm, and returns the staged file. Path keeps its content until Commit.
func Stage(path string, data []byte, perm os.FileMode) (*Staged, error) {
	staged := &Staged{target: path, data: data, perm: perm, rename: os.Rename}
	if err := staged.stage(); err != nil {
		return nil, fmt.Errorf("write %s: %w", path, err)
	}
	return staged, nil
}

// Path returns the name of the staging file, which holds the data until Commit or Abort.
func (s *Staged) Path() string {
	return s.name
}

// Commit renames the staging file over the target and syncs the directory. A staging file that a sweep removed while its writer was stalled is staged again once.
func (s *Staged) Commit() error {
	err := s.rename(s.name, s.target)
	if errors.Is(err, fs.ErrNotExist) {
		if err = s.stage(); err != nil {
			return fmt.Errorf("write %s: %w", s.target, err)
		}
		err = s.rename(s.name, s.target)
	}
	if err != nil {
		return fmt.Errorf("write %s: %w", s.target, errors.Join(err, remove(s.name)))
	}
	if err := syncDirectory(filepath.Dir(s.target)); err != nil {
		return fmt.Errorf("write %s: %w", s.target, err)
	}
	return nil
}

// Abort removes the staging file of a write that was not committed. It is safe after Commit and on a name that is already gone.
func (s *Staged) Abort() {
	if err := remove(s.name); err != nil {
		slog.Warn("remove staged file", "file", s.name, "err", err)
	}
}

func (s *Staged) stage() error {
	staging, err := os.CreateTemp(filepath.Dir(s.target), "."+filepath.Base(s.target)+".*")
	if err != nil {
		return err
	}
	s.name = staging.Name()
	if err := writeStaged(staging, s.data, s.perm); err != nil {
		return errors.Join(err, remove(s.name))
	}
	return nil
}

// Sweep removes the staging files that a Write left beside path and that are at least ten minutes old, which means their writer died between staging and rename. A younger staging file may belong to a live writer, so Sweep keeps it and is safe to call while writers of path run. Sweep is not called on each save of a state file or each compaction of a transcript: the daemon sweeps those once at startup, since a directory read per save is not worth it on the hot path.
func Sweep(path string) error {
	if path == "" {
		return nil
	}
	base := filepath.Base(path)
	return sweepDir(filepath.Dir(path), func(name string) bool {
		return isStagingName(name, base)
	})
}

// SweepDir removes the stale staging files of the files in dir whose names end with suffix, with the same rules as Sweep. The daemon uses it at startup for the transcripts directory, so a transcript of a session no longer in state keeps no residue.
func SweepDir(dir, suffix string) error {
	return sweepDir(dir, func(name string) bool {
		return isSuffixedStagingName(name, suffix)
	})
}

func sweepDir(dir string, isStaging func(name string) bool) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("sweep %s: %w", dir, err)
	}
	var errs []error
	for _, entry := range entries {
		if entry.IsDir() || !isStaging(entry.Name()) {
			continue
		}
		info, err := entry.Info()
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			errs = append(errs, err)
			continue
		}
		if time.Since(info.ModTime()) >= abandonedAfter {
			errs = append(errs, remove(filepath.Join(dir, entry.Name())))
		}
	}
	return errors.Join(errs...)
}

// SweepLogged runs Sweep and logs a failure at debug level, for callers that carry on whatever the sweep finds.
func SweepLogged(path string) {
	if err := Sweep(path); err != nil {
		slog.Debug("staging files not swept", "path", path, "err", err)
	}
}

func isStagingName(name, base string) bool {
	suffix, found := strings.CutPrefix(name, "."+base+".")
	return found && isRandomSuffix(suffix)
}

func isSuffixedStagingName(name, suffix string) bool {
	rest, found := strings.CutPrefix(name, ".")
	if !found {
		return false
	}
	dot := strings.LastIndexByte(rest, '.')
	if dot < 0 {
		return false
	}
	stem := rest[:dot]
	return len(stem) > len(suffix) && strings.HasSuffix(stem, suffix) && isRandomSuffix(rest[dot+1:])
}

func isRandomSuffix(suffix string) bool {
	if suffix == "" {
		return false
	}
	for _, digit := range suffix {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	return true
}

func writeStaged(staging *os.File, data []byte, perm os.FileMode) error {
	_, writeErr := staging.Write(data)
	return errors.Join(writeErr, staging.Chmod(perm), staging.Sync(), staging.Close())
}

func remove(name string) error {
	if err := os.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}
