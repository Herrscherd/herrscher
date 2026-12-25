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
	projectionKeptDir   = ".kept"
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

// ProjectionReport lists the copies left in place because a person changed them by hand, or because herrscher does not manage them, and the copies set aside, moved out of the session's directory to the paths relative to Base, because their skill is no longer active for the session.
type ProjectionReport struct {
	Diverged []string
	SetAside []string
}

type sessionCopies struct {
	base   *os.Root
	sess   *os.Root
	name   string
	held   manifest
	next   manifest
	record func(manifest) error
}

type copyOutcome struct {
	diverged bool
	setAside string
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
	copies := sessionCopies{
		base: base,
		sess: sess,
		name: projection.Session,
		held: held,
		next: maps.Clone(held),
		record: func(current manifest) error {
			return writeManifest(base, manifestName, current)
		},
	}
	report, err := l.syncSession(copies, projection.Dirs, standings)
	return report, errors.Join(err, finishSession(sess), copies.record(copies.next))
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

func (l *Library) syncSession(copies sessionCopies, dirs []string, standings []Standing) (ProjectionReport, error) {
	var report ProjectionReport
	var errs []error
	wanted := wantedCopies(standings, dirs)
	for _, key := range sortedWanted(wanted) {
		outcome, err := l.projectOne(copies, key, wanted[key])
		errs = append(errs, err)
		if outcome.diverged {
			report.Diverged = append(report.Diverged, key)
		}
		if outcome.setAside != "" {
			report.SetAside = append(report.SetAside, outcome.setAside)
		}
	}
	for _, key := range sortedHeld(copies.held) {
		if _, ok := wanted[key]; ok {
			continue
		}
		setAside, err := dropOne(copies, key)
		errs = append(errs, err)
		if err != nil {
			continue
		}
		if setAside != "" {
			report.SetAside = append(report.SetAside, setAside)
		}
		delete(copies.next, key)
	}
	unmanaged, err := unmanagedCopies(copies.sess, dirs, copies.held, wanted)
	errs = append(errs, err)
	report.Diverged = append(report.Diverged, unmanaged...)
	slices.Sort(report.Diverged)
	slices.Sort(report.SetAside)
	return report, errors.Join(errs...)
}

func (l *Library) projectOne(copies sessionCopies, key string, standing Standing) (copyOutcome, error) {
	want := Copy{Version: standing.Current.Number, Digest: standing.Current.Digest}
	state, onDisk, err := copyStateOf(copies.sess, key, copies.held[key], want)
	if err != nil {
		return copyOutcome{diverged: state == copyDiverged}, err
	}
	if state == copyClean && onDisk.Digest == want.Digest {
		copies.next[key] = want
		return copyOutcome{}, nil
	}
	stageErr := l.stageCopy(copies.sess, projectionStaging, standing)
	if state == copyDiverged {
		return copies.divergedCopy(key, stageErr)
	}
	if stageErr != nil {
		if _, corrupt := errors.AsType[*CorruptError](stageErr); corrupt {
			delete(copies.next, key)
			return copyOutcome{}, errors.Join(stageErr, copies.sess.RemoveAll(key))
		}
		return copyOutcome{}, stageErr
	}
	copies.next[key] = Copy{Version: onDisk.Version, Digest: onDisk.Digest, Pending: &want}
	if err := copies.record(copies.next); err != nil {
		return copyOutcome{}, err
	}
	if err := placeCopy(copies.sess, projectionStaging, key); err != nil {
		return copyOutcome{}, err
	}
	copies.next[key] = want
	return copyOutcome{}, nil
}

func (c sessionCopies) divergedCopy(key string, stageErr error) (copyOutcome, error) {
	if _, corrupt := errors.AsType[*CorruptError](stageErr); !corrupt {
		return copyOutcome{diverged: true}, stageErr
	}
	setAside, err := c.setAside(key)
	if err != nil {
		return copyOutcome{diverged: true}, errors.Join(stageErr, err)
	}
	delete(c.next, key)
	return copyOutcome{setAside: setAside}, stageErr
}

func dropOne(copies sessionCopies, key string) (string, error) {
	state, _, err := copyStateOf(copies.sess, key, copies.held[key], Copy{})
	if err != nil {
		return "", err
	}
	if state == copyAbsent {
		return "", nil
	}
	if state == copyClean {
		return "", copies.sess.RemoveAll(key)
	}
	return copies.setAside(key)
}

func (c sessionCopies) setAside(key string) (string, error) {
	keptDir := path.Join(projectionKeptDir, c.name)
	if err := ensureDir(c.base, keptDir); err != nil {
		return "", err
	}
	dest, err := freeKeptName(c.base, keptDir, path.Base(key))
	if err != nil {
		return "", err
	}
	if err := c.base.Rename(path.Join(c.name, key), dest); err != nil {
		return "", err
	}
	return dest, nil
}

func freeKeptName(base *os.Root, dir, skill string) (string, error) {
	for n := 1; ; n++ {
		candidate := path.Join(dir, fmt.Sprintf("%s-%d", skill, n))
		_, err := base.Lstat(candidate)
		if errors.Is(err, fs.ErrNotExist) {
			return candidate, nil
		}
		if err != nil {
			return "", err
		}
	}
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
	for index := range standings {
		if standings[index].Reason != ReasonActive {
			continue
		}
		for _, dir := range dirs {
			wanted[path.Join(dir, standings[index].Name)] = standings[index]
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
