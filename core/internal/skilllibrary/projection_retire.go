package skilllibrary

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"strings"

	"github.com/Herrscherd/herrscher/internal/filelock"
	"github.com/Herrscherd/herrscher/internal/localname"
)

// RetireProjection removes the projection of a session that is gone: the clean copies go, the copies a person changed are set aside under the kept directory and reported, and the session directory, its manifest and its lock go with them.
func RetireProjection(ctx context.Context, projection Projection) (ProjectionReport, error) {
	if err := checkProjectionSession(projection.Session); err != nil {
		return ProjectionReport{}, err
	}
	base, err := openProjectionBase(projection.Base)
	if err != nil {
		return ProjectionReport{}, err
	}
	report, err := retireIn(ctx, base, projection)
	return report, errors.Join(err, base.Close())
}

// RetireAbandoned retires the projections left in base by sessions that isSession no longer names, such as a session removed while the daemon was stopped, and returns the names it retired.
func RetireAbandoned(ctx context.Context, base string, dirs []string, isSession func(name string) bool) ([]string, error) {
	root, err := openProjectionBase(base)
	if err != nil {
		return nil, err
	}
	var retired []string
	var errs []error
	for _, session := range abandonedSessions(root) {
		if isSession(session) {
			continue
		}
		_, err := retireIn(ctx, root, Projection{Base: base, Session: session, Dirs: dirs})
		errs = append(errs, err)
		retired = append(retired, session)
	}
	return retired, errors.Join(append(errs, root.Close())...)
}

func checkProjectionSession(session string) error {
	if err := localname.Check(session); err != nil {
		return err
	}
	if strings.HasPrefix(session, ".") {
		return fmt.Errorf("%q: %w", session, ErrHiddenSession)
	}
	return nil
}

func retireIn(ctx context.Context, base *os.Root, projection Projection) (ProjectionReport, error) {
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
	report, err := retireSession(base, projection, held)
	if err != nil {
		return report, err
	}
	return report, errors.Join(
		removeIfPresent(base, projection.Session),
		removeIfPresent(base, manifestName),
		removeIfPresent(base, projectionLockFile+projection.Session),
	)
}

func retireSession(base *os.Root, projection Projection, held manifest) (ProjectionReport, error) {
	sess, err := base.OpenRoot(projection.Session)
	if errors.Is(err, fs.ErrNotExist) {
		return ProjectionReport{}, nil
	}
	if err != nil {
		return ProjectionReport{}, err
	}
	report, errs := retireCopies(base, sess, projection, held)
	return report, errors.Join(append(errs, sess.Close())...)
}

func retireCopies(base, sess *os.Root, projection Projection, held manifest) (ProjectionReport, []error) {
	copies := sessionCopies{base: base, sess: sess, name: projection.Session, held: held, next: maps.Clone(held)}
	var report ProjectionReport
	var errs []error
	for _, key := range sortedHeld(held) {
		outcome, err := dropOne(copies, key)
		errs = append(errs, err)
		if outcome.setAside != "" {
			report.SetAside = append(report.SetAside, outcome.setAside)
		}
	}
	unmanaged, err := unmanagedCopies(sess, projection.Dirs, held, nil)
	errs = append(errs, err)
	for _, key := range unmanaged {
		setAside, setErr := copies.setAside(key)
		errs = append(errs, setErr)
		if setErr == nil {
			report.SetAside = append(report.SetAside, setAside)
		}
	}
	return report, append(errs, sess.RemoveAll(projectionStaging))
}

func removeIfPresent(base *os.Root, name string) error {
	err := base.RemoveAll(name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

func abandonedSessions(root *os.Root) []string {
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil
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
	return sessions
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
