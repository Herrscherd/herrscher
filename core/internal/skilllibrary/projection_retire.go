package skilllibrary

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"path"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/internal/filelock"
	"github.com/Herrscherd/herrscher/internal/localname"
)

// RetireProjection removes the projection of a session that is gone: the clean copies go, the copies a person changed are set aside under the kept directory and reported, and the session directory, its manifest and its lock go with them. It touches nothing when projection.Live reports the session as live again.
func RetireProjection(ctx context.Context, projection Projection) (ProjectionReport, error) {
	if err := CheckProjectionSession(projection.Session); err != nil {
		return ProjectionReport{}, err
	}
	base, err := openProjectionBase(projection.Base)
	if err != nil {
		return ProjectionReport{}, err
	}
	report, err := retireIn(ctx, base, projection)
	return report, errors.Join(err, base.Close())
}

// Retirement is the outcome of retiring the projection of one session RetireAbandoned found without a live session: what it set aside, and the error that stopped it, if any.
type Retirement struct {
	Session string
	Report  ProjectionReport
	Err     error
}

// RetireAbandoned retires the projections left in base by sessions that isSession no longer names, such as a session removed while the daemon was stopped. One session's failure does not stop the others: each outcome comes back in the order the sessions were found, and the error only reports a failure to list or close base.
func RetireAbandoned(ctx context.Context, base string, dirs []string, isSession func(name string) bool, bound time.Duration) ([]Retirement, error) {
	root, err := openProjectionBase(base)
	if err != nil {
		return nil, err
	}
	sessions, listErr := abandonedSessions(root)
	var outcomes []Retirement
	for _, session := range sessions {
		if isSession(session) {
			continue
		}
		projection := Projection{Base: base, Session: session, Dirs: dirs, Live: func() (bool, error) { return isSession(session), nil }}
		report, err := retireWithin(ctx, root, projection, bound)
		outcomes = append(outcomes, Retirement{Session: session, Report: report, Err: err})
	}
	return outcomes, errors.Join(listErr, root.Close())
}

func retireWithin(ctx context.Context, base *os.Root, projection Projection, bound time.Duration) (ProjectionReport, error) {
	bounded, cancel := context.WithTimeout(ctx, bound)
	defer cancel()
	return retireIn(bounded, base, projection)
}

func retireIn(ctx context.Context, base *os.Root, projection Projection) (ProjectionReport, error) {
	unlock, err := filelock.AcquireAndRemoveIn(ctx, base, projectionLockFile+projection.Session)
	if err != nil {
		return ProjectionReport{}, err
	}
	defer unlock()
	if projection.Live != nil {
		live, liveErr := projection.Live()
		if liveErr != nil || live {
			return ProjectionReport{}, liveErr
		}
	}
	prior, err := readProjectionRecord(base, projection.Session)
	if errors.Is(err, ErrManifestUnreadable) {
		return setAsideUnreadable(base, projection.Session, projection.Dirs)
	}
	if err != nil {
		return ProjectionReport{}, err
	}
	return retireHeld(base, projection.Session, projection.Dirs, prior.Copies)
}

func setAsideUnreadable(base *os.Root, session string, dirs []string) (ProjectionReport, error) {
	var report ProjectionReport
	kept, err := moveToKept(base, session, recordName(session), recordName(session))
	if err != nil {
		return report, err
	}
	report.SetAside = append(report.SetAside, kept)
	retired, err := retireHeld(base, session, dirs, make(manifest))
	report.SetAside = append(report.SetAside, retired.SetAside...)
	report.Diverged = append(report.Diverged, retired.Diverged...)
	return report, err
}

func retireHeld(base *os.Root, session string, dirs []string, held manifest) (ProjectionReport, error) {
	report, err := retireSession(base, session, dirs, held)
	if err != nil {
		return report, err
	}
	return report, errors.Join(
		removeIfPresent(base, session),
		removeIfPresent(base, recordName(session)),
	)
}

func retireReplaced(base *os.Root, projection Projection, held manifest) (ProjectionReport, error) {
	report, err := retireHeld(base, projection.Session, projection.Dirs, held)
	if err == nil {
		return report, nil
	}
	setAside, setErr := setAsideSession(base, projection.Session)
	if setAside != "" {
		report.SetAside = append(report.SetAside, setAside)
	}
	return report, errors.Join(err, setErr, removeIfPresent(base, recordName(projection.Session)))
}

func setAsideSession(base *os.Root, session string) (string, error) {
	_, err := base.Lstat(session)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return moveToKept(base, session, session, session)
}

func retireSession(base *os.Root, session string, dirs []string, held manifest) (ProjectionReport, error) {
	sess, err := base.OpenRoot(session)
	if errors.Is(err, fs.ErrNotExist) {
		return ProjectionReport{}, nil
	}
	if err != nil {
		return ProjectionReport{}, err
	}
	report, errs := retireCopies(base, sess, session, dirs, held)
	return report, errors.Join(append(errs, sess.Close())...)
}

func retireCopies(base, sess *os.Root, session string, dirs []string, held manifest) (ProjectionReport, []error) {
	copies := sessionCopies{base: base, sess: sess, name: session, held: held, next: maps.Clone(held)}
	var report ProjectionReport
	var errs []error
	for _, key := range sortedHeld(held) {
		outcome, err := dropOne(copies, key)
		errs = append(errs, err)
		if outcome.setAside != "" {
			report.SetAside = append(report.SetAside, outcome.setAside)
		}
	}
	unmanaged, err := unmanagedCopies(sess, dirs, held, nil)
	errs = append(errs, err)
	for _, key := range unmanaged {
		setAside, setErr := copies.setAside(key)
		errs = append(errs, setErr)
		if setErr == nil {
			report.SetAside = append(report.SetAside, setAside)
		}
	}
	errs = append(errs, sess.RemoveAll(projectionStaging))
	leftovers, err := sweepSession(base, sess, session)
	errs = append(errs, err)
	report.SetAside = append(report.SetAside, leftovers...)
	return report, errs
}

func sweepSession(base, sess *os.Root, session string) ([]string, error) {
	entries, err := fs.ReadDir(sess.FS(), ".")
	if err != nil {
		return nil, err
	}
	var kept []string
	var errs []error
	for _, entry := range entries {
		held, holdErr := holdsContent(sess.FS(), entry.Name(), entry)
		if holdErr != nil {
			errs = append(errs, holdErr)
			continue
		}
		if !held {
			errs = append(errs, sess.RemoveAll(entry.Name()))
			continue
		}
		dest, moveErr := moveToKept(base, session, path.Join(session, entry.Name()), entry.Name())
		errs = append(errs, moveErr)
		if moveErr == nil {
			kept = append(kept, dest)
		}
	}
	return kept, errors.Join(errs...)
}

func holdsContent(fsys fs.FS, name string, entry fs.DirEntry) (bool, error) {
	if !entry.IsDir() {
		return true, nil
	}
	children, err := fs.ReadDir(fsys, name)
	if err != nil {
		return false, err
	}
	for _, child := range children {
		held, err := holdsContent(fsys, path.Join(name, child.Name()), child)
		if err != nil || held {
			return held, err
		}
	}
	return false, nil
}

func removeIfPresent(base *os.Root, name string) error {
	err := base.RemoveAll(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func abandonedSessions(root *os.Root) ([]string, error) {
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, err
	}
	seen := make(map[string]bool)
	var sessions []string
	for _, entry := range entries {
		session, ok := sessionOfEntry(entry)
		if !ok || seen[session] || localname.Check(session) != nil {
			continue
		}
		seen[session] = true
		sessions = append(sessions, session)
	}
	return sessions, nil
}

func sessionOfEntry(entry fs.DirEntry) (string, bool) {
	name := entry.Name()
	switch {
	case strings.HasPrefix(name, ".manifest-") && strings.HasSuffix(name, ".json"):
		return strings.TrimSuffix(strings.TrimPrefix(name, ".manifest-"), ".json"), true
	case strings.HasPrefix(name, projectionLockFile):
		return strings.TrimPrefix(name, projectionLockFile), true
	case entry.IsDir() && !strings.HasPrefix(name, "."):
		return name, true
	}
	return "", false
}
