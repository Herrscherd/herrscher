// Package participants keeps, for each session, the append-only journal of the people who wrote in it.
package participants

import (
	"log/slog"
	"os"
	"path/filepath"

	"github.com/Herrscherd/herrscher/internal/jsonl"
)

const (
	dirMode  = 0o750
	fileMode = 0o600
)

// Append records userID in the append-only journal at path (one id
// per line). It is idempotent: if userID is already present, the file is left
// untouched and added is false. A missing parent directory is created.
//
// The append is one write to a file opened for appending, so the bridge child
// may append while the daemon reads the journal, which it never writes.
func Append(log *slog.Logger, path, userID string) (bool, error) {
	if path == "" || userID == "" {
		return false, nil
	}
	for _, id := range Read(log, path) {
		if id == userID {
			return false, nil
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), dirMode); err != nil {
		return false, err
	}
	if _, err := jsonl.AppendLine(path, []byte(userID), fileMode); err != nil {
		return false, err
	}
	return true, nil
}

// Read returns the de-duplicated user ids in the journal at path,
// in first-seen order. A missing file yields an empty slice (no error: the
// journal is best-effort observability).
func Read(log *slog.Logger, path string) []string {
	if path == "" {
		return nil
	}
	lines, err := jsonl.Lines(path)
	if err != nil {
		log.Debug("participants not read", "err", err)
		return nil
	}
	var out []string
	seen := make(map[string]bool)
	for _, line := range lines {
		recordID := string(line)
		if seen[recordID] {
			continue
		}
		seen[recordID] = true
		out = append(out, recordID)
	}
	return out
}

// Remove deletes the journal at path. A missing file is not
// an error (called on session close to avoid leaking participants/*.log).
func Remove(path string) error {
	if path == "" {
		return nil
	}
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// Path returns the journal path for session name under dir
// (dir/participants/<name>.log). Both the supervisor (which tells the bridge
// where to append) and the handler (which reads it) call this so they agree.
func Path(dir, name string) string {
	return filepath.Join(dir, "participants", name+".log")
}
