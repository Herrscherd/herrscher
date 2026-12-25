// Package atomicfile replaces a file in one step, so readers never see a partial file.
package atomicfile

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/internal/filelock"
	"github.com/Herrscherd/herrscher/internal/localname"
)

const (
	abandonedAfter  = 10 * time.Minute
	stagingAttempts = 16
	stagingMode     = os.FileMode(0o600)
	scratchDirMode  = os.FileMode(0o700)
	scratchLock     = ".lock"
)

// Write replaces path with data and sets its mode to exactly perm, whatever the umask.
func Write(path string, data []byte, perm os.FileMode) error {
	staged, err := Stage(path, data, perm)
	if err != nil {
		return err
	}
	return staged.Commit()
}

// WriteIn is Write for the file name inside root, every step of which stays confined to root.
func WriteIn(root *os.Root, name string, data []byte, perm os.FileMode) error {
	if err := localname.Check(name); err != nil {
		return err
	}
	return writeChecked(root, name, data, perm)
}

// WriteStream replaces path with what src yields, copied to the staging file as it is read, so a large stream is never held in memory. The stream is read once: a staging file swept while its writer stalled fails the commit rather than being written again empty.
func WriteStream(path string, src io.Reader, perm os.FileMode) error {
	staged, err := stagePath(path, copyFill(src), perm, false)
	if err != nil {
		return err
	}
	return staged.Commit()
}

// Staged is data written beside its target and not yet renamed over it. Commit renames it into place and Abort removes it; one of the two ends it.
type Staged struct {
	root       *os.Root
	opened     bool
	name       string
	label      string
	staging    string
	perm       os.FileMode
	fill       func(io.Writer) error
	replayable bool
	finished   bool
	rename     func(from, to string) error
}

// Stage writes data beside path, with the mode exactly perm, and returns the staged file. Path keeps its content until Commit.
func Stage(path string, data []byte, perm os.FileMode) (*Staged, error) {
	return stagePath(path, bytesFill(data), perm, true)
}

// StageIn is Stage for the file name inside root, every step of which stays confined to root. The root stays open for the caller.
func StageIn(root *os.Root, name string, data []byte, perm os.FileMode) (*Staged, error) {
	if err := localname.Check(name); err != nil {
		return nil, err
	}
	return stageChecked(root, name, data, perm)
}

func stageChecked(root *os.Root, name string, data []byte, perm os.FileMode) (*Staged, error) {
	return stageIn(root, name, name, bytesFill(data), perm, true)
}

func writeChecked(root *os.Root, name string, data []byte, perm os.FileMode) error {
	staged, err := stageChecked(root, name, data, perm)
	if err != nil {
		return err
	}
	return staged.Commit()
}

// Path returns the full name of the staging file, which holds the data until Commit or Abort.
func (s *Staged) Path() string {
	return filepath.Join(s.root.Name(), s.staging)
}

// Commit renames the staging file over the target and syncs the directory. A staging file that a sweep removed while its writer was stalled is staged again once, when the data is still at hand.
func (s *Staged) Commit() error {
	defer s.release()
	err := s.rename(s.staging, s.name)
	if errors.Is(err, fs.ErrNotExist) && s.replayable {
		if err = s.stage(); err != nil {
			return fmt.Errorf("write %s: %w", s.label, err)
		}
		err = s.rename(s.staging, s.name)
	}
	if err != nil {
		return fmt.Errorf("write %s: %w", s.label, errors.Join(err, s.removeStaging()))
	}
	if err := syncDirectory(s.root); err != nil {
		return fmt.Errorf("write %s: %w", s.label, err)
	}
	return nil
}

// Abort removes the staging file of a write that was not committed and reports a removal that failed. It does nothing after Commit.
func (s *Staged) Abort() error {
	if s.finished {
		return nil
	}
	err := s.removeStaging()
	if err != nil {
		slog.Warn("remove staged file", "file", s.Path(), "err", err)
	}
	s.release()
	return err
}

func stagePath(path string, fill func(io.Writer) error, perm os.FileMode, replayable bool) (*Staged, error) {
	name := filepath.Base(path)
	if err := localname.Check(name); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return nil, fmt.Errorf("write %s: %w", path, err)
	}
	staged, err := stageIn(root, name, path, fill, perm, replayable)
	if err != nil {
		return nil, errors.Join(err, root.Close())
	}
	staged.opened = true
	return staged, nil
}

func stageIn(root *os.Root, name, label string, fill func(io.Writer) error, perm os.FileMode, replayable bool) (*Staged, error) {
	sweepStaleStaging(root, name)
	staged := &Staged{root: root, name: name, label: label, perm: perm, fill: fill, replayable: replayable, rename: root.Rename}
	if err := staged.stage(); err != nil {
		return nil, fmt.Errorf("write %s: %w", label, err)
	}
	return staged, nil
}

func bytesFill(data []byte) func(io.Writer) error {
	return func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	}
}

func copyFill(src io.Reader) func(io.Writer) error {
	return func(w io.Writer) error {
		_, err := io.Copy(w, src)
		return err
	}
}

func (s *Staged) stage() error {
	staging, name, err := s.createStaging()
	if err != nil {
		return s.located(err)
	}
	s.staging = name
	if err := writeStaged(staging, s.fill, s.perm); err != nil {
		return errors.Join(s.located(err), s.removeStaging())
	}
	return nil
}

func (s *Staged) located(err error) error {
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		return &fs.PathError{Op: pathErr.Op, Path: filepath.Join(s.root.Name(), pathErr.Path), Err: pathErr.Err}
	}
	return err
}

func (s *Staged) createStaging() (*os.File, string, error) {
	for range stagingAttempts {
		name := filepath.Join(filepath.Dir(s.name), "."+filepath.Base(s.name)+"."+strconv.FormatInt(time.Now().UnixNano(), 10))
		file, err := s.root.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, stagingMode)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		return file, name, err
	}
	return nil, "", fmt.Errorf("create a staging file for %s: %w", s.label, fs.ErrExist)
}

func (s *Staged) removeStaging() error {
	if err := s.root.Remove(s.staging); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

func (s *Staged) release() {
	s.finished = true
	if s.opened {
		if err := s.root.Close(); err != nil {
			slog.Warn("close staged directory", "file", s.label, "err", err)
		}
		s.opened = false
	}
}

// Update replaces path with the content change returns for it, under one exclusive lock held across processes so that two updaters never lose each other's change. A missing file reads as nil, and nothing is written when change returns the bytes already there.
func Update(ctx context.Context, path string, perm os.FileMode, change func(current []byte) ([]byte, error)) error {
	root, err := os.OpenRoot(filepath.Dir(path))
	if err != nil {
		return fmt.Errorf("open the directory of %s: %w", path, err)
	}
	return errors.Join(UpdateIn(ctx, root, filepath.Base(path), perm, change), root.Close())
}

// UpdateIn is Update for the file name inside root, every step of which stays confined to root.
func UpdateIn(ctx context.Context, root *os.Root, name string, perm os.FileMode, change func(current []byte) ([]byte, error)) error {
	if err := localname.Check(name); err != nil {
		return err
	}
	release, err := filelock.AcquireIn(ctx, root, "."+name+".lock")
	if err != nil {
		return fmt.Errorf("lock %s: %w", name, err)
	}
	defer release()
	current, err := root.ReadFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		current = nil
	} else if err != nil {
		return fmt.Errorf("read %s: %w", name, err)
	}
	next, err := change(current)
	if err != nil {
		return err
	}
	if bytes.Equal(current, next) {
		return nil
	}
	return writeChecked(root, name, next, perm)
}

// SweepIn removes the stale staging files of the file name inside root, with the rule every write through root already applies to its own target. It serves a file that may never be written again, such as one read at startup.
func SweepIn(root *os.Root, name string) error {
	if err := localname.Check(name); err != nil {
		return err
	}
	return sweepNamedStaging(root, name)
}

func sweepNamedStaging(root *os.Root, name string) error {
	return sweepStagingIn(root, filepath.Dir(name), func(entry string) bool {
		return isStagingName(entry, filepath.Base(name))
	})
}

// SweepDirIn removes the stale staging files of the files inside root whose names end with suffix, with the same rules as SweepIn.
func SweepDirIn(root *os.Root, suffix string) error {
	return sweepStagingIn(root, ".", func(entry string) bool {
		return isSuffixedStagingName(entry, suffix)
	})
}

// SweepDir is SweepDirIn for the folder dir, and does nothing when it does not exist yet.
func SweepDir(dir, suffix string) error {
	return WithRoot(dir, func(root *os.Root) error {
		return SweepDirIn(root, suffix)
	})
}

// WithRoot runs use on the root of dir, and does nothing when dir does not exist yet.
func WithRoot(dir string, use func(root *os.Root) error) error {
	root, err := os.OpenRoot(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("sweep %s: %w", dir, err)
	}
	return errors.Join(use(root), root.Close())
}

func sweepStaleStaging(root *os.Root, name string) {
	if err := sweepNamedStaging(root, name); err != nil {
		slog.Debug("staging files not swept", "dir", root.Name(), "file", name, "err", err)
	}
}

func sweepStagingIn(root *os.Root, dir string, isStaging func(name string) bool) error {
	entries, err := fs.ReadDir(root.FS(), dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("sweep %s: %w", root.Name(), err)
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
			errs = append(errs, removeIn(root, filepath.Join(dir, entry.Name())))
		}
	}
	return errors.Join(errs...)
}

// MakeScratchIn creates a private directory whose name starts with prefix inside root/rel, creating rel when it is missing, and returns its path with the function that removes it. Every step stays confined to root. Before it creates one, it removes the scratch directories of prefix that a dead preparer left, which are at least ten minutes old and not locked. The new directory is locked until cleanup runs, so a preparer that runs longer than ten minutes keeps its files, and cleanup removes the directories of rel that it created and left empty. The root stays open for the caller, and cleanup must run before the caller closes it.
func MakeScratchIn(root *os.Root, rel, prefix string) (string, func(), error) {
	return MakeScratchInContext(context.Background(), root, rel, prefix)
}

// MakeScratchInContext is MakeScratchIn whose wait for the scratch lock ends when ctx is done.
func MakeScratchInContext(ctx context.Context, root *os.Root, rel, prefix string) (string, func(), error) {
	clean := filepath.Clean(rel)
	if err := localname.Check(clean); err != nil {
		return "", nil, err
	}
	return makeScratch(ctx, root, clean, prefix, scratchSeams{})
}

type scratchSeams struct {
	afterMkdir func()
	beforeLock func(name string)
}

func makeScratch(ctx context.Context, root *os.Root, rel, prefix string, seams scratchSeams) (string, func(), error) {
	var err error
	for range stagingAttempts {
		var scratch string
		var cleanup func()
		scratch, cleanup, err = makeScratchOnce(ctx, root, rel, prefix, seams)
		if !errors.Is(err, fs.ErrNotExist) {
			return scratch, cleanup, err
		}
	}
	return "", nil, err
}

func makeScratchOnce(ctx context.Context, root *os.Root, rel, prefix string, seams scratchSeams) (string, func(), error) {
	created := missingBelow(root, rel)
	fail := func(err error, dir *os.Root) (string, func(), error) {
		if dir != nil {
			err = errors.Join(err, dir.Close())
		}
		pruneCreated(root, created)
		return "", nil, err
	}
	if err := root.MkdirAll(rel, scratchDirMode); err != nil {
		return fail(fmt.Errorf("create %s: %w", filepath.Join(root.Name(), rel), err), nil)
	}
	if seams.afterMkdir != nil {
		seams.afterMkdir()
	}
	dir, err := root.OpenRoot(rel)
	if err != nil {
		return fail(fmt.Errorf("open %s: %w", filepath.Join(root.Name(), rel), err), nil)
	}
	if err = sweepScratchIn(dir, prefix); err != nil {
		slog.Debug("scratch directories not swept", "dir", dir.Name(), "err", err)
	}
	name, err := createScratchIn(dir, prefix)
	if err != nil {
		return fail(err, dir)
	}
	if seams.beforeLock != nil {
		seams.beforeLock(name)
	}
	release, err := filelock.AcquireIn(ctx, dir, filepath.Join(name, scratchLock))
	if err != nil {
		return fail(errors.Join(err, dir.RemoveAll(name)), dir)
	}
	cleanup := func() {
		if err := dir.RemoveAll(name); err != nil {
			slog.Warn("remove the scratch directory", "dir", filepath.Join(dir.Name(), name), "err", err)
		}
		release()
		if err := dir.Close(); err != nil {
			slog.Warn("close scratch directory root", "dir", dir.Name(), "err", err)
		}
		pruneCreated(root, created)
	}
	return filepath.Join(root.Name(), rel, name), cleanup, nil
}

func missingBelow(root *os.Root, rel string) []string {
	var missing []string
	for current := rel; current != "."; current = filepath.Dir(current) {
		if _, err := root.Stat(current); err == nil {
			break
		}
		missing = append(missing, current)
	}
	return missing
}

func pruneCreated(root *os.Root, created []string) {
	for _, dir := range created {
		if err := root.Remove(dir); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return
		}
	}
}

func createScratchIn(root *os.Root, prefix string) (string, error) {
	for range stagingAttempts {
		name := prefix + strconv.FormatInt(time.Now().UnixNano(), 10)
		err := root.Mkdir(name, scratchDirMode)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		return name, err
	}
	return "", fmt.Errorf("create a scratch directory in %s: %w", root.Name(), fs.ErrExist)
}

func sweepScratchIn(root *os.Root, prefix string) error {
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return fmt.Errorf("sweep %s: %w", root.Name(), err)
	}
	var errs []error
	for _, entry := range entries {
		if !entry.IsDir() || !strings.HasPrefix(entry.Name(), prefix) {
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
			errs = append(errs, removeAbandonedScratch(root, entry.Name()))
		}
	}
	return errors.Join(errs...)
}

func removeAbandonedScratch(root *os.Root, name string) error {
	scratch, err := root.OpenRoot(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	release, held, err := filelock.TryAcquireAndRemoveIn(scratch, scratchLock)
	if err != nil || !held {
		return errors.Join(err, scratch.Close())
	}
	removeErr := root.RemoveAll(name)
	release()
	return errors.Join(removeErr, scratch.Close())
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

func writeStaged(staging *os.File, fill func(io.Writer) error, perm os.FileMode) error {
	writeErr := fill(staging)
	return errors.Join(writeErr, staging.Chmod(perm), staging.Sync(), staging.Close())
}

func removeIn(root *os.Root, name string) error {
	if err := root.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return nil
}

// ReadIn reads the file name of dir and never follows a link out of dir.
func ReadIn(dir, name string) ([]byte, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	data, err := root.ReadFile(name)
	return data, errors.Join(err, root.Close())
}
