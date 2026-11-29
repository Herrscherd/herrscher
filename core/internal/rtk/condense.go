package rtk

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Herrscherd/herrscher/core/internal/control"
)

const (
	condenseDir    = "condensed"
	rawPattern     = "out-*.raw"
	rawSuffix      = ".raw"
	dirMode        = 0o700
	exitNotStarted = 127
	exitUnstorable = 1
	exitSignaled   = 1

	MaxCondensedInput int64 = 8 << 20
)

var errNotADirectory = errors.New("condensed output directory is not a directory")

// Job is one command the agent asked to run, condensed: its argv runs once, its complete output is kept in Dir, and the output it prints is the rtk filter of that output, followed by the path of the kept file.
type Job struct {
	Dir     string
	Binary  string
	Filter  string
	Argv    []string
	Keep    int
	Stdout  io.Writer
	Marker  func(path string) string
	Skipped func(limit int64) string

	inputLimit int64
}

// CondensedDir is the directory a session's complete outputs are kept in, under the daemon's state directory.
func CondensedDir(partDir, session string) string {
	return filepath.Join(partDir, condenseDir, control.SafeSessionName(session))
}

// RemoveCondensed deletes the complete outputs a session kept, when the session is removed.
func RemoveCondensed(partDir, session string) error {
	return os.RemoveAll(CondensedDir(partDir, session))
}

// Run executes the job's argv once and keeps its stdout and stderr byte for byte in a 0600 file under Dir, which is private to the daemon. It then prints the filtered output and the marker naming that file, and returns the command's exit code. Outputs above MaxCondensedInput are printed as written, followed by the Skipped line, because rtk is not given inputs that large. The command has no timeout of its own: it runs until it exits or ctx is cancelled. When the command cannot start or its output cannot be kept, it returns an error and the command's output is not printed.
func Run(ctx context.Context, job Job) (int, error) {
	if err := ensurePrivateDir(job.Dir); err != nil {
		return exitUnstorable, err
	}
	raw, err := os.CreateTemp(job.Dir, rawPattern)
	if err != nil {
		return exitUnstorable, err
	}
	code, runErr := execute(ctx, job.Argv, raw)
	closeErr := raw.Close()
	if runErr != nil {
		return exitNotStarted, errors.Join(runErr, os.Remove(raw.Name()))
	}
	if closeErr != nil {
		return exitUnstorable, closeErr
	}
	if err := show(ctx, job, raw.Name()); err != nil {
		return exitUnstorable, err
	}
	prune(job.Dir, job.Keep)
	return code, nil
}

func ensurePrivateDir(dir string) error {
	if err := os.MkdirAll(dir, dirMode); err != nil {
		return err
	}
	info, err := os.Lstat(dir)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("%s: %w", dir, errNotADirectory)
	}
	if info.Mode().Perm() != dirMode {
		return os.Chmod(dir, dirMode)
	}
	return nil
}

func execute(ctx context.Context, argv []string, out io.Writer) (int, error) {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Stdout = out
	cmd.Stderr = out
	err := cmd.Run()
	if err == nil {
		return 0, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		if code := exit.ExitCode(); code >= 0 {
			return code, nil
		}
		return exitSignaled, nil
	}
	return 0, err
}

func show(ctx context.Context, job Job, path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()
	out := &lineWriter{w: job.Stdout, endsLine: true}
	if err := copyShown(ctx, job, file, out); err != nil {
		return err
	}
	if !out.endsLine {
		if _, err := fmt.Fprintln(out); err != nil {
			return err
		}
	}
	_, err = fmt.Fprintln(out, job.Marker(path))
	return err
}

func copyShown(ctx context.Context, job Job, file *os.File, out *lineWriter) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	limit := job.inputLimit
	if limit == 0 {
		limit = MaxCondensedInput
	}
	if info.Size() > limit {
		if _, err := io.Copy(out, file); err != nil {
			return err
		}
		if !out.endsLine {
			if _, err := fmt.Fprintln(out); err != nil {
				return err
			}
		}
		_, err := fmt.Fprintln(out, job.Skipped(limit))
		return err
	}
	if job.Binary != "" && job.Filter != "" {
		if filtered, ok := Pipe(ctx, job.Binary, job.Filter, file); ok {
			_, err := out.Write(filtered)
			return err
		}
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			return err
		}
	}
	_, err = io.Copy(out, file)
	return err
}

type lineWriter struct {
	w        io.Writer
	endsLine bool
}

func (l *lineWriter) Write(chunk []byte) (int, error) {
	n, err := l.w.Write(chunk)
	if n > 0 {
		l.endsLine = chunk[n-1] == '\n'
	}
	return n, err
}

func prune(dir string, keep int) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	var kept []fs.DirEntry
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), rawSuffix) {
			kept = append(kept, entry)
		}
	}
	if len(kept) <= keep {
		return
	}
	slices.SortFunc(kept, func(a, b fs.DirEntry) int {
		return modTime(b).Compare(modTime(a))
	})
	for _, stale := range kept[keep:] {
		if err := os.Remove(filepath.Join(dir, stale.Name())); err != nil {
			slog.Warn("stale condensed output not removed", "file", stale.Name(), "err", err)
		}
	}
}

func modTime(entry fs.DirEntry) time.Time {
	info, err := entry.Info()
	if err != nil {
		return time.Time{}
	}
	return info.ModTime()
}
