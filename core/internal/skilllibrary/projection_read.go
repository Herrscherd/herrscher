package skilllibrary

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"

	"github.com/Herrscherd/herrscher/core/internal/obs"
)

const projectionReadAttempts = 3

// ProjectionEdit is one copy of a session's projection that a person changed by hand and herrscher no longer updates, or one copy kept aside for the session. Path is where the copy sits on this machine.
type ProjectionEdit struct {
	Name string
	Path string
	Kept bool
}

// SessionSkills is what the skills say in one session: the standing of every library skill, the copies of its projection a person changed or kept aside, and the projection root that could not be read, when it could not.
type SessionSkills struct {
	Standings []Standing
	Edits     []ProjectionEdit
	Fault     *RootFault
}

// InspectProjection reads the copies of the session's projection that a person changed by hand, against the digest herrscher recorded for them, and the copies kept aside for the session. It only reads: it takes no lock, creates no directory and writes no manifest, so the projection stays byte for byte as it was. A projection that does not exist holds nothing. A copy whose record entry moves while it is read is read again, up to a few attempts; on the last one, a copy whose entry still moves is left out rather than announced.
func InspectProjection(base, session string) ([]ProjectionEdit, error) {
	return inspectProjection(base, session, func(*os.Root) {})
}

func inspectProjection(base, session string, betweenReads func(*os.Root)) ([]ProjectionEdit, error) {
	if err := CheckProjectionSession(session); err != nil {
		return nil, err
	}
	root, err := os.OpenRoot(base)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { obs.LogCleanup(root.Close()) }()
	edits, err := editedCopies(root, base, session, betweenReads)
	if err != nil {
		return nil, err
	}
	kept, err := keptCopies(root, base, session)
	return append(edits, kept...), err
}

func editedCopies(root *os.Root, base, session string, betweenReads func(*os.Root)) ([]ProjectionEdit, error) {
	for attempt := 1; ; attempt++ {
		before, err := readProjectionRecord(root, session)
		if err != nil {
			return nil, err
		}
		diverged, err := divergedCopies(root, session, before)
		if err != nil {
			return nil, err
		}
		betweenReads(root)
		after, err := readProjectionRecord(root, session)
		if err != nil {
			return nil, err
		}
		if before.same(after) {
			return divergedEdits(base, session, diverged), nil
		}
		if attempt == projectionReadAttempts {
			return divergedEdits(base, session, withoutMoved(diverged, before.Copies, after.Copies)), nil
		}
	}
}

func divergedCopies(root *os.Root, session string, record projectionRecord) ([]string, error) {
	sess, err := root.OpenRoot(session)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { obs.LogCleanup(sess.Close()) }()
	var diverged []string
	for _, key := range sortedHeld(record.Copies) {
		state, _, readErr := copyStateOf(sess, key, record.Copies[key], record.Copies[key])
		if readErr != nil {
			return nil, readErr
		}
		if state == copyDiverged {
			diverged = append(diverged, key)
		}
	}
	return diverged, nil
}

func withoutMoved(keys []string, before, after manifest) []string {
	kept := make([]string, 0, len(keys))
	for _, key := range keys {
		if latest, recorded := after[key]; recorded && before[key].same(latest) {
			kept = append(kept, key)
		}
	}
	return kept
}

func divergedEdits(base, session string, keys []string) []ProjectionEdit {
	var edits []ProjectionEdit
	for _, key := range keys {
		edits = append(edits, ProjectionEdit{Name: path.Base(key), Path: filepath.Join(base, session, filepath.FromSlash(key))})
	}
	return edits
}

func keptCopies(root *os.Root, base, session string) ([]ProjectionEdit, error) {
	keptDir := path.Join(projectionKeptDir, session)
	kept, err := root.OpenRoot(keptDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { obs.LogCleanup(kept.Close()) }()
	entries, err := fs.ReadDir(kept.FS(), ".")
	if err != nil {
		return nil, err
	}
	edits := make([]ProjectionEdit, 0, len(entries))
	for _, entry := range entries {
		edits = append(edits, ProjectionEdit{Name: entry.Name(), Path: filepath.Join(base, filepath.FromSlash(keptDir), entry.Name()), Kept: true})
	}
	return edits, nil
}
