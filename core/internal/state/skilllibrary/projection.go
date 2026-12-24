package skilllibrary

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path"
	"slices"
	"strings"

	"github.com/Herrscherd/herrscher/core/skills"
	"github.com/Herrscherd/herrscher/internal/atomicfile"
	"github.com/Herrscherd/herrscher/internal/filelock"
	"github.com/Herrscherd/herrscher/internal/localname"
)

const (
	projectionStaging   = ".staging"
	projectionLockFile  = ".lock-"
	projectionRecordFmt = ".manifest-%s.json"
	projectionDirPerm   = fs.FileMode(0o700)
	projectionFilePerm  = fs.FileMode(0o600)
)

// ErrManifestUnreadable reports a projection manifest that exists but cannot be parsed.
var ErrManifestUnreadable = errors.New("skill projection manifest unreadable")

// ErrPathNotDirectory reports a projection path component that is not a plain directory.
var ErrPathNotDirectory = errors.New("skill projection path is not a plain directory")

// Projection names where a session's copies go: Base is the directory holding one entry per session, Session the session's own directory in it, and Dirs the skill directories declared by the backends.
type Projection struct {
	Base    string
	Session string
	Dirs    []string
}

// Copy records the version and digest of a copy herrscher wrote into a session. Pending is the copy herrscher is about to write in its place, recorded before the old copy is removed, so that a copy stopped at any step is still recognised as herrscher's.
type Copy struct {
	Version int    `json:"version"`
	Digest  string `json:"digest"`
	Pending *Copy  `json:"pending,omitempty"`
}

type manifest map[string]Copy

// ProjectionReport lists the copies that were changed by hand, or that herrscher does not manage, and were left in place.
type ProjectionReport struct {
	Diverged []string
}

type copyState uint8

const (
	copyAbsent copyState = iota + 1
	copyClean
	copyDiverged
)

// Project brings the copies of the session's projection level with the active standings: it writes the missing or outdated copies, removes the clean copies that are no longer wanted, and keeps every copy that was changed by hand, reporting it instead.
func (l *Library) Project(ctx context.Context, projection Projection, standings []Standing) (ProjectionReport, error) {
	if err := localname.Check(projection.Session); err != nil {
		return ProjectionReport{}, err
	}
	base, err := openProjectionBase(projection.Base)
	if err != nil {
		return ProjectionReport{}, err
	}
	report, err := l.projectIn(ctx, base, projection, standings)
	return report, errors.Join(err, base.Close())
}

func (l *Library) projectIn(ctx context.Context, base *os.Root, projection Projection, standings []Standing) (ProjectionReport, error) {
	unlock, err := filelock.AcquireIn(ctx, base, projectionLockFile+projection.Session)
	if err != nil {
		return ProjectionReport{}, err
	}
	defer unlock()
	manifestName := fmt.Sprintf(projectionRecordFmt, projection.Session)
	held, err := readManifest(base, manifestName)
	if err != nil {
		return ProjectionReport{}, err
	}
	sess, err := openSession(base, projection.Session)
	if err != nil {
		return ProjectionReport{}, err
	}
	next := maps.Clone(held)
	record := func(current manifest) error {
		return writeManifest(base, manifestName, current)
	}
	report, err := l.syncSession(sess, projection.Dirs, standings, held, next, record)
	return report, errors.Join(err, finishSession(sess), record(next))
}

func openProjectionBase(dir string) (*os.Root, error) {
	if err := os.MkdirAll(dir, projectionDirPerm); err != nil {
		return nil, err
	}
	return os.OpenRoot(dir)
}

func openSession(base *os.Root, session string) (*os.Root, error) {
	if err := ensureDir(base, session); err != nil {
		return nil, err
	}
	sess, err := base.OpenRoot(session)
	if err != nil {
		return nil, err
	}
	if err := resetStaging(sess); err != nil {
		return nil, errors.Join(err, sess.Close())
	}
	return sess, nil
}

func finishSession(sess *os.Root) error {
	return errors.Join(sess.RemoveAll(projectionStaging), sess.Close())
}

func resetStaging(sess *os.Root) error {
	if err := sess.RemoveAll(projectionStaging); err != nil {
		return err
	}
	return sess.Mkdir(projectionStaging, projectionDirPerm)
}

func (l *Library) syncSession(sess *os.Root, dirs []string, standings []Standing, held, next manifest, record func(manifest) error) (ProjectionReport, error) {
	var report ProjectionReport
	var errs []error
	wanted := wantedCopies(standings, dirs)
	for _, key := range sortedWanted(wanted) {
		diverged, err := l.projectOne(sess, key, wanted[key], held, next, record)
		errs = append(errs, err)
		if diverged {
			report.Diverged = append(report.Diverged, key)
		}
	}
	for _, key := range sortedHeld(held) {
		if _, ok := wanted[key]; ok {
			continue
		}
		state, err := dropOne(sess, key, held[key])
		errs = append(errs, err)
		if state == copyDiverged {
			report.Diverged = append(report.Diverged, key)
			continue
		}
		delete(next, key)
	}
	unmanaged, err := unmanagedCopies(sess, dirs, held, wanted)
	errs = append(errs, err)
	report.Diverged = append(report.Diverged, unmanaged...)
	slices.Sort(report.Diverged)
	return report, errors.Join(errs...)
}

func (l *Library) projectOne(sess *os.Root, key string, standing Standing, held, next manifest, record func(manifest) error) (bool, error) {
	want := Copy{Version: standing.Current.Number, Digest: standing.Current.Digest}
	state, onDisk, err := copyStateOf(sess, key, held[key], want)
	if err != nil {
		return state == copyDiverged, err
	}
	if state == copyClean && onDisk.Digest == want.Digest {
		next[key] = want
		return false, nil
	}
	stageErr := l.stageCopy(sess, projectionStaging, standing)
	if state == copyDiverged {
		return true, stageErr
	}
	if stageErr != nil {
		if _, corrupt := errors.AsType[*CorruptError](stageErr); corrupt {
			delete(next, key)
			return false, errors.Join(stageErr, sess.RemoveAll(key))
		}
		return false, stageErr
	}
	next[key] = Copy{Version: onDisk.Version, Digest: onDisk.Digest, Pending: &want}
	if err := record(next); err != nil {
		return false, err
	}
	if err := placeCopy(sess, projectionStaging, key); err != nil {
		return false, err
	}
	next[key] = want
	return false, nil
}

func dropOne(sess *os.Root, key string, prior Copy) (copyState, error) {
	state, _, err := copyStateOf(sess, key, prior, Copy{})
	if err != nil || state != copyClean {
		return state, err
	}
	return state, sess.RemoveAll(key)
}

func (l *Library) stageCopy(sess *os.Root, stage string, standing Standing) error {
	content, err := l.OpenVersion(standing.Name, standing.Current.Number)
	if err != nil {
		return err
	}
	digest, copyErr := copyIntoStage(sess, stage, content.FS())
	if copyErr == nil && digest != standing.Current.Digest {
		copyErr = &CorruptError{Skill: standing.Name, Err: fmt.Errorf("version %d: %w", standing.Current.Number, ErrDigestMismatch)}
	}
	return errors.Join(copyErr, content.Close())
}

func copyIntoStage(sess *os.Root, stage string, src fs.FS) (string, error) {
	if err := sess.RemoveAll(stage); err != nil {
		return "", err
	}
	if err := sess.Mkdir(stage, projectionDirPerm); err != nil {
		return "", err
	}
	dst, err := sess.OpenRoot(stage)
	if err != nil {
		return "", err
	}
	ins, err := copyFiles(dst, src)
	return ins.digest, errors.Join(err, dst.Close())
}

func placeCopy(sess *os.Root, stage, key string) error {
	if err := ensureDir(sess, path.Dir(key)); err != nil {
		return err
	}
	if err := sess.RemoveAll(key); err != nil {
		return err
	}
	return sess.Rename(stage, key)
}

func copyStateOf(sess *os.Root, key string, prior, want Copy) (copyState, Copy, error) {
	info, err := sess.Lstat(key)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return copyAbsent, Copy{}, nil
	case err != nil:
		return copyDiverged, Copy{}, err
	case !info.IsDir():
		return copyDiverged, Copy{}, nil
	}
	digest, err := skills.TreeDigest(sess.FS(), key)
	if err != nil {
		return copyDiverged, Copy{}, err
	}
	if digest == want.Digest {
		return copyClean, Copy{Version: want.Version, Digest: digest}, nil
	}
	if recorded, ok := prior.recognise(digest); ok {
		return copyClean, recorded, nil
	}
	return copyDiverged, Copy{}, nil
}

func (c Copy) recognise(digest string) (Copy, bool) {
	switch {
	case digest == c.Digest:
		return Copy{Version: c.Version, Digest: digest}, true
	case c.Pending != nil && digest == c.Pending.Digest:
		return Copy{Version: c.Pending.Version, Digest: digest}, true
	}
	return Copy{}, false
}

func unmanagedCopies(sess *os.Root, dirs []string, held manifest, wanted map[string]Standing) ([]string, error) {
	var keys []string
	for _, dir := range dirs {
		entries, err := fs.ReadDir(sess.FS(), dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		for _, entry := range entries {
			key := path.Join(dir, entry.Name())
			_, inHeld := held[key]
			_, inWanted := wanted[key]
			if !inHeld && !inWanted {
				keys = append(keys, key)
			}
		}
	}
	return keys, nil
}

func ensureDir(root *os.Root, dir string) error {
	current := ""
	for part := range strings.SplitSeq(dir, "/") {
		current = path.Join(current, part)
		info, err := root.Lstat(current)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			if mkErr := root.Mkdir(current, projectionDirPerm); mkErr != nil {
				return mkErr
			}
		case err != nil:
			return err
		case !info.IsDir():
			return fmt.Errorf("%s: %w", current, ErrPathNotDirectory)
		}
	}
	return nil
}

func wantedCopies(standings []Standing, dirs []string) map[string]Standing {
	wanted := make(map[string]Standing)
	for _, standing := range standings {
		if standing.Reason != ReasonActive {
			continue
		}
		for _, dir := range dirs {
			wanted[path.Join(dir, standing.Name)] = standing
		}
	}
	return wanted
}

func readManifest(base *os.Root, name string) (manifest, error) {
	data, err := base.ReadFile(name)
	if errors.Is(err, fs.ErrNotExist) {
		return make(manifest), nil
	}
	if err != nil {
		return nil, err
	}
	var held manifest
	if err := json.Unmarshal(data, &held); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrManifestUnreadable, err)
	}
	if held == nil {
		held = make(manifest)
	}
	return held, nil
}

func writeManifest(base *os.Root, name string, held manifest) error {
	data, err := json.MarshalIndent(held, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.WriteIn(base, name, data, projectionFilePerm)
}

func sortedWanted(wanted map[string]Standing) []string {
	keys := make([]string, 0, len(wanted))
	for key := range wanted {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}

func sortedHeld(held manifest) []string {
	keys := make([]string, 0, len(held))
	for key := range held {
		keys = append(keys, key)
	}
	slices.Sort(keys)
	return keys
}
