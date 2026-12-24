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
)

var (
	ErrManifestUnreadable = errors.New("skill projection manifest unreadable")
	ErrPathNotDirectory   = errors.New("skill projection path is not a plain directory")
)

type Projection struct {
	Base    string
	Session string
	Dirs    []string
}

type Copy struct {
	Version int    `json:"version"`
	Digest  string `json:"digest"`
}

type manifest map[string]Copy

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
func (l *Library) Project(ctx context.Context, p Projection, standings []Standing) (ProjectionReport, error) {
	if err := localname.Check(p.Session); err != nil {
		return ProjectionReport{}, err
	}
	if err := os.MkdirAll(p.Base, 0o700); err != nil {
		return ProjectionReport{}, err
	}
	base, err := os.OpenRoot(p.Base)
	if err != nil {
		return ProjectionReport{}, err
	}
	defer base.Close()
	unlock, err := filelock.AcquireIn(ctx, base, projectionLockFile+p.Session)
	if err != nil {
		return ProjectionReport{}, err
	}
	defer unlock()
	manifestName := fmt.Sprintf(projectionRecordFmt, p.Session)
	held, err := readManifest(base, manifestName)
	if err != nil {
		return ProjectionReport{}, err
	}
	if err := ensureDir(base, p.Session); err != nil {
		return ProjectionReport{}, err
	}
	sess, err := base.OpenRoot(p.Session)
	if err != nil {
		return ProjectionReport{}, err
	}
	defer sess.Close()
	if err := sess.RemoveAll(projectionStaging); err != nil {
		return ProjectionReport{}, err
	}
	if err := sess.Mkdir(projectionStaging, 0o700); err != nil {
		return ProjectionReport{}, err
	}
	defer sess.RemoveAll(projectionStaging)
	wanted := wantedCopies(standings, p.Dirs)
	next := maps.Clone(held)
	var report ProjectionReport
	var errs []error
	for _, key := range sortedWanted(wanted) {
		diverged, err := l.projectOne(sess, key, wanted[key], held, next)
		if err != nil {
			errs = append(errs, err)
		}
		if diverged {
			report.Diverged = append(report.Diverged, key)
		}
	}
	for _, key := range sortedHeld(held) {
		if _, ok := wanted[key]; ok {
			continue
		}
		state, err := l.dropOne(sess, key, held[key])
		if err != nil {
			errs = append(errs, err)
		}
		switch state {
		case copyDiverged:
			report.Diverged = append(report.Diverged, key)
		default:
			delete(next, key)
		}
	}
	if err := writeManifest(base, manifestName, next); err != nil {
		errs = append(errs, err)
	}
	return report, errors.Join(errs...)
}

func (l *Library) projectOne(sess *os.Root, key string, st Standing, held, next manifest) (bool, error) {
	prior, tracked := held[key]
	state, err := copyStateOf(sess, key, prior, tracked)
	if err != nil || state == copyDiverged {
		return state == copyDiverged, err
	}
	want := Copy{Version: st.Current.Number, Digest: st.Current.Digest}
	if state == copyClean && prior.Digest == want.Digest {
		next[key] = want
		return false, nil
	}
	if err := l.stageCopy(sess, projectionStaging, st); err != nil {
		return false, err
	}
	if err := placeCopy(sess, projectionStaging, key); err != nil {
		return false, err
	}
	next[key] = want
	return false, nil
}

func (l *Library) dropOne(sess *os.Root, key string, prior Copy) (copyState, error) {
	state, err := copyStateOf(sess, key, prior, true)
	if err != nil {
		return state, err
	}
	if state == copyClean {
		return state, sess.RemoveAll(key)
	}
	return state, nil
}

func (l *Library) stageCopy(sess *os.Root, stage string, st Standing) error {
	content, err := l.OpenVersion(st.Name, st.Current.Number)
	if err != nil {
		return err
	}
	defer content.Close()
	if err := sess.RemoveAll(stage); err != nil {
		return err
	}
	if err := sess.Mkdir(stage, 0o700); err != nil {
		return err
	}
	dst, err := sess.OpenRoot(stage)
	if err != nil {
		return err
	}
	defer dst.Close()
	ins, err := copyFiles(dst, content.FS())
	if err != nil {
		return err
	}
	if ins.digest != st.Current.Digest {
		return &CorruptError{Skill: st.Name, Err: fmt.Errorf("version %d: %w", st.Current.Number, ErrDigestMismatch)}
	}
	return nil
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

func copyStateOf(sess *os.Root, key string, prior Copy, tracked bool) (copyState, error) {
	info, err := sess.Lstat(key)
	if errors.Is(err, fs.ErrNotExist) {
		return copyAbsent, nil
	}
	if err != nil {
		return copyDiverged, err
	}
	if !info.IsDir() || !tracked {
		return copyDiverged, nil
	}
	digest, err := skills.TreeDigest(sess.FS(), key)
	if err != nil {
		return copyDiverged, err
	}
	if digest != prior.Digest {
		return copyDiverged, nil
	}
	return copyClean, nil
}

func ensureDir(root *os.Root, dir string) error {
	current := ""
	for part := range strings.SplitSeq(dir, "/") {
		current = path.Join(current, part)
		info, err := root.Lstat(current)
		switch {
		case errors.Is(err, fs.ErrNotExist):
			if err := root.Mkdir(current, 0o700); err != nil {
				return err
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
		return manifest{}, nil
	}
	if err != nil {
		return nil, err
	}
	var held manifest
	if err := json.Unmarshal(data, &held); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrManifestUnreadable, err)
	}
	if held == nil {
		held = manifest{}
	}
	return held, nil
}

func writeManifest(base *os.Root, name string, held manifest) error {
	data, err := json.MarshalIndent(held, "", "  ")
	if err != nil {
		return err
	}
	return atomicfile.WriteIn(base, name, data, 0o600)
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
