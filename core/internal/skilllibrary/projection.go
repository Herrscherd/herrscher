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

// ErrHiddenSession reports a session name that starts with a dot, a name the projection reserves for its own entries.
var ErrHiddenSession = errors.New("skill projection session name starts with a dot")

// Projection names where a session's copies go: Base is the directory holding one entry per session, Session the session's own directory in it, and Dirs the skill directories declared by the backends.
type Projection struct {
	Base        string
	Session     string
	Incarnation string
	Dirs        []string
	Live        func() (bool, error)
}

// Copy records the version and digest of a copy herrscher wrote into a session, and in Pending the copy about to replace it.
type Copy struct {
	Version int    `json:"version"`
	Digest  string `json:"digest"`
	Pending *Copy  `json:"pending,omitempty"`
}

func (c Copy) same(other Copy) bool {
	if c.Version != other.Version || c.Digest != other.Digest {
		return false
	}
	if c.Pending == nil || other.Pending == nil {
		return c.Pending == other.Pending
	}
	return c.Pending.same(*other.Pending)
}

type manifest map[string]Copy

type projectionRecord struct {
	Incarnation string   `json:"incarnation"`
	Copies      manifest `json:"copies"`
}

func (r projectionRecord) same(other projectionRecord) bool {
	return r.Incarnation == other.Incarnation && maps.EqualFunc(r.Copies, other.Copies, Copy.same)
}

// ProjectionReport lists the copies left in place although herrscher did not write them so, the paths under Base of the copies set aside, and the version of each skill whose copies were all checked in place.
type ProjectionReport struct {
	Diverged []string
	SetAside []string
	Placed   map[string]int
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
	placed   int
	diverged bool
	setAside string
	released bool
}

type copyState uint8

const (
	copyAbsent copyState = iota + 1
	copyClean
	copyDiverged
	copyUnknown
)

// Project brings the copies of the session's projection level with the active standings: it writes the missing or outdated copies, removes the clean copies of the skills that are not active, and never erases a copy that was changed by hand: it keeps it and reports it while its skill is active, and sets it aside otherwise. The copies of a skill whose condition is unknown stay as they are.
func (l *Library) Project(ctx context.Context, projection Projection, standings []Standing) (ProjectionReport, error) {
	if err := CheckProjectionSession(projection.Session); err != nil {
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
	unlock, err := filelock.AcquireAndRemoveIn(ctx, base, projectionLockFile+projection.Session)
	if err != nil {
		return ProjectionReport{}, err
	}
	defer unlock()
	if projection.Live != nil {
		live, liveErr := projection.Live()
		if liveErr != nil || !live {
			return ProjectionReport{}, liveErr
		}
	}
	var report ProjectionReport
	prior, err := readProjectionRecord(base, projection.Session)
	if errors.Is(err, ErrManifestUnreadable) {
		unreadable, setErr := setAsideUnreadable(base, projection.Session, projection.Dirs)
		report = unreadable
		if setErr != nil {
			return report, setErr
		}
		prior = projectionRecord{Copies: make(manifest)}
	} else if err != nil {
		return report, err
	}
	if prior.Incarnation != projection.Incarnation {
		replaced, replaceErr := retireOrSetAside(base, projection.Session, projection.Dirs, prior.Copies)
		report.SetAside = append(report.SetAside, replaced.SetAside...)
		report.Diverged = append(report.Diverged, replaced.Diverged...)
		if replaceErr != nil {
			return report, replaceErr
		}
		prior = projectionRecord{Incarnation: projection.Incarnation, Copies: make(manifest)}
	}
	sess, err := openSession(base, projection.Session)
	if err != nil {
		return report, err
	}
	copies := sessionCopies{
		base: base,
		sess: sess,
		name: projection.Session,
		held: prior.Copies,
		next: maps.Clone(prior.Copies),
		record: func(current manifest) error {
			return writeProjectionRecord(base, projection.Session, projectionRecord{Incarnation: projection.Incarnation, Copies: current})
		},
	}
	synced, err := l.syncSession(copies, projection.Dirs, standings)
	report.Diverged = append(report.Diverged, synced.Diverged...)
	report.SetAside = append(report.SetAside, synced.SetAside...)
	report.Placed = synced.Placed
	return report, errors.Join(err, finishSession(sess), copies.record(copies.next))
}

// CheckProjectionSession refuses a session name that cannot name a projection: one that is not a plain local name, and one that starts with a dot, which the projection reserves for its own entries.
func CheckProjectionSession(session string) error {
	if err := localname.Check(session); err != nil {
		return err
	}
	if strings.HasPrefix(session, ".") {
		return fmt.Errorf("%q: %w", session, ErrHiddenSession)
	}
	return nil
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
	checked := make(checkedCopies, len(copies.held))
	var errs []error
	wanted := copiesWithReason(standings, dirs, ReasonActive)
	pending := copiesWithReason(standings, dirs, ReasonConditionUnknown)
	for _, key := range sortedWanted(wanted) {
		outcome, err := l.projectOne(copies, key, wanted[key])
		errs = append(errs, err)
		checked.add(key, outcome.placed)
		if outcome.diverged {
			report.Diverged = append(report.Diverged, key)
		}
		if outcome.setAside != "" {
			report.SetAside = append(report.SetAside, outcome.setAside)
		}
	}
	for _, key := range sortedHeld(copies.held) {
		_, isWanted := wanted[key]
		if isWanted {
			continue
		}
		if _, isPending := pending[key]; isPending {
			version, stateErr := heldVersion(copies, key)
			errs = append(errs, stateErr)
			checked.add(key, version)
			continue
		}
		outcome, err := dropOne(copies, key)
		errs = append(errs, err)
		if outcome.setAside != "" {
			report.SetAside = append(report.SetAside, outcome.setAside)
		}
		if outcome.released {
			delete(copies.next, key)
		}
	}
	known := maps.Clone(wanted)
	maps.Copy(known, pending)
	unmanaged, err := unmanagedCopies(copies.sess, dirs, copies.held, known)
	errs = append(errs, err)
	report.Diverged = append(report.Diverged, unmanaged...)
	slices.Sort(report.Diverged)
	slices.Sort(report.SetAside)
	report.Placed = checked.placed()
	return report, errors.Join(errs...)
}

type checkedCopies map[string][]int

func (c checkedCopies) add(key string, version int) {
	name := path.Base(key)
	c[name] = append(c[name], version)
}

func (c checkedCopies) placed() map[string]int {
	placed := make(map[string]int, len(c))
	for name, versions := range c {
		if lowest := slices.Min(versions); lowest > 0 {
			placed[name] = lowest
		}
	}
	return placed
}

func heldVersion(copies sessionCopies, key string) (int, error) {
	state, onDisk, err := copyStateOf(copies.sess, key, copies.held[key], Copy{})
	if state != copyClean {
		return 0, err
	}
	return onDisk.Version, err
}

func (l *Library) projectOne(copies sessionCopies, key string, standing Standing) (copyOutcome, error) {
	want := Copy{Version: standing.Current.Number, Digest: standing.Current.Digest}
	state, onDisk, readErr := copyStateOf(copies.sess, key, copies.held[key], want)
	if state == copyUnknown {
		return copyOutcome{}, readErr
	}
	if state == copyClean && onDisk.Digest == want.Digest {
		copies.next[key] = want
		return copyOutcome{placed: want.Version}, nil
	}
	stageErr := l.stageCopy(copies.sess, projectionStaging, standing)
	if state == copyDiverged {
		outcome, err := copies.divergedCopy(key, stageErr)
		return outcome, errors.Join(readErr, err)
	}
	if stageErr != nil {
		if _, corrupt := errors.AsType[*CorruptError](stageErr); corrupt {
			delete(copies.next, key)
			return copyOutcome{}, errors.Join(stageErr, copies.sess.RemoveAll(key))
		}
		return copyOutcome{placed: onDisk.Version}, stageErr
	}
	copies.next[key] = Copy{Version: onDisk.Version, Digest: onDisk.Digest, Pending: &want}
	if err := copies.record(copies.next); err != nil {
		return copyOutcome{placed: onDisk.Version}, err
	}
	if err := placeCopy(copies.sess, projectionStaging, key); err != nil {
		return copyOutcome{}, err
	}
	copies.next[key] = want
	return copyOutcome{placed: want.Version}, nil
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

func dropOne(copies sessionCopies, key string) (copyOutcome, error) {
	state, _, readErr := copyStateOf(copies.sess, key, copies.held[key], Copy{})
	switch state {
	case copyUnknown:
		return copyOutcome{}, readErr
	case copyAbsent:
		return copyOutcome{released: true}, nil
	case copyClean:
		err := copies.sess.RemoveAll(key)
		return copyOutcome{released: err == nil}, err
	case copyDiverged:
	}
	setAside, err := copies.setAside(key)
	return copyOutcome{setAside: setAside, released: err == nil}, errors.Join(readErr, err)
}

func (c sessionCopies) setAside(key string) (string, error) {
	return moveToKept(c.base, c.name, path.Join(c.name, key), path.Base(key))
}

func moveToKept(base *os.Root, session, from, label string) (string, error) {
	keptDir := path.Join(projectionKeptDir, session)
	if err := ensureDir(base, keptDir); err != nil {
		return "", err
	}
	dest, err := freeKeptName(base, keptDir, label)
	if err != nil {
		return "", err
	}
	if err := base.Rename(from, dest); err != nil {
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
		return copyUnknown, Copy{}, err
	case !info.IsDir():
		return copyDiverged, Copy{}, nil
	}
	fits, err := fitsSkillShape(sess.FS(), key)
	if err != nil || !fits {
		return copyDiverged, Copy{}, err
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

func fitsSkillShape(fsys fs.FS, root string) (bool, error) {
	var files int
	var total int64
	fits := true
	err := fs.WalkDir(fsys, root, func(_ string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		if !entry.Type().IsRegular() {
			fits = false
			return fs.SkipAll
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		files++
		total += info.Size()
		if files > skills.MaxSkillFiles || info.Size() > skills.MaxSkillFileBytes || total > skills.MaxSkillBytes {
			fits = false
			return fs.SkipAll
		}
		return nil
	})
	return fits, err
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

func copiesWithReason(standings []Standing, dirs []string, reason Reason) map[string]Standing {
	copies := make(map[string]Standing)
	for index := range standings {
		if standings[index].Reason != reason {
			continue
		}
		for _, dir := range dirs {
			copies[path.Join(dir, standings[index].Name)] = standings[index]
		}
	}
	return copies
}

func recordName(session string) string {
	return fmt.Sprintf(projectionRecordFmt, session)
}

func readProjectionRecord(base *os.Root, session string) (projectionRecord, error) {
	data, err := base.ReadFile(recordName(session))
	if errors.Is(err, fs.ErrNotExist) {
		return projectionRecord{Copies: make(manifest)}, nil
	}
	if err != nil {
		return projectionRecord{}, err
	}
	var rec projectionRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		return projectionRecord{}, fmt.Errorf("%w: %w", ErrManifestUnreadable, err)
	}
	if rec.Copies == nil {
		rec.Copies = make(manifest)
	}
	return rec, nil
}

func writeProjectionRecord(base *os.Root, session string, rec projectionRecord) error {
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.WriteIn(base, recordName(session), data, projectionFilePerm)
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
