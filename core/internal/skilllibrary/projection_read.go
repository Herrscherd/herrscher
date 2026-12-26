package skilllibrary

import (
	"errors"
	"io/fs"
	"os"
	"path"
	"path/filepath"
)

// ProjectionEdit is one copy of a session's projection that a person changed by hand and herrscher no longer updates, or one copy kept aside for the session. Path is where the copy sits on this machine.
type ProjectionEdit struct {
	Name string
	Path string
	Kept bool
}

// SessionSkills is what the skills say in one session: the standing of every library skill, and the copies of its projection a person changed or kept aside.
type SessionSkills struct {
	Standings []Standing
	Edits     []ProjectionEdit
}

// InspectProjection reads the copies of the session's projection that a person changed by hand, against the digest herrscher recorded for them, and the copies kept aside for the session. It only reads: it takes no lock, creates no directory and writes no manifest, so the projection stays byte for byte as it was. A projection that does not exist holds nothing.
func InspectProjection(base, session string, dirs []string, standings []Standing) ([]ProjectionEdit, error) {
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
	defer func() { _ = root.Close() }()
	edits, err := editedCopies(root, base, session)
	if err != nil {
		return nil, err
	}
	kept, err := keptCopies(root, base, session)
	return append(edits, kept...), err
}

func editedCopies(root *os.Root, base, session string) ([]ProjectionEdit, error) {
	record, err := readProjectionRecord(root, session)
	if err != nil {
		return nil, err
	}
	sess, err := root.OpenRoot(session)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = sess.Close() }()
	var edits []ProjectionEdit
	for _, key := range sortedHeld(record.Copies) {
		state, _, readErr := copyStateOf(sess, key, record.Copies[key], record.Copies[key])
		if readErr != nil {
			return edits, readErr
		}
		if state == copyDiverged {
			edits = append(edits, ProjectionEdit{Name: path.Base(key), Path: filepath.Join(base, session, filepath.FromSlash(key))})
		}
	}
	return edits, nil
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
	defer func() { _ = kept.Close() }()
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
