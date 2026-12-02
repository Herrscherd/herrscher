package rtk

import (
	"context"
	"crypto/rand"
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
	rawPrefix      = "out-"
	rawSuffix      = ".raw"
	dirMode        = 0o700
	rawMode        = 0o600
	exitNotStarted = 127
	exitUnstorable = 1
	exitSignaled   = 1
)

// MaxCondensedInput is the largest kept output, in bytes, that rtk is given to condense.
const MaxCondensedInput int64 = 8 << 20

var errNotADirectory = errors.New("condensed output directory is not a directory")

// Job is one command the agent asked to run, condensed: its argv runs once, its complete output is kept in the session directory under StateDir, and the output it prints is the rtk filter of that output, followed by the path of the kept file.
type Job struct {
	StateDir string
	Session  string
	Binary   string
	Filter   string
	Argv     []string
	Keep     int
	Stdout   io.Writer
	Marker   func(path string) string
	Skipped  func(limit int64) string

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

// Run executes the job's argv once and keeps its stdout and stderr byte for byte in a 0600 file in the session directory, which is private to the daemon and reached only through a root confined to the state directory. It then prints the filtered output and the marker naming that file, and returns the command's exit code. A command that exits with a non-zero code has its output printed as written, without the filter. A command that exits with zero is filtered even when it writes errors to stderr, because the exit code is the failure contract. Outputs above MaxCondensedInput are printed as written, followed by the Skipped line, because rtk is not given inputs that large. The command has no timeout of its own: it runs until it exits or ctx is cancelled. When the command cannot start or its output cannot be kept, it returns an error and the command's output is not printed. When the command ran but its output cannot be shown, it returns the command's exit code with that error.
func Run(ctx context.Context, job Job) (int, error) {
	dir, err := openSessionDir(job)
	if err != nil {
		return exitUnstorable, err
	}
	code, runErr := keep(ctx, job, dir)
	return code, errors.Join(runErr, dir.Close())
}

func keep(ctx context.Context, job Job, dir *os.Root) (int, error) {
	name, raw, err := createRaw(dir)
	if err != nil {
		return exitUnstorable, err
	}
	code, runErr := execute(ctx, job.Argv, raw)
	closeErr := raw.Close()
	if runErr != nil {
		return exitNotStarted, errors.Join(runErr, dir.Remove(name))
	}
	if closeErr != nil {
		return exitUnstorable, closeErr
	}
	if showErr := show(ctx, presented(job, code), dir, name, filepath.Join(CondensedDir(job.StateDir, job.Session), name)); showErr != nil {
		return code, fmt.Errorf("show condensed output: %w", showErr)
	}
	prune(dir, job.Keep)
	return code, nil
}

func presented(job Job, code int) Job {
	if code != 0 {
		job.Filter = ""
	}
	return job
}

func openSessionDir(job Job) (*os.Root, error) {
	if err := os.MkdirAll(job.StateDir, dirMode); err != nil {
		return nil, err
	}
	state, err := os.OpenRoot(job.StateDir)
	if err != nil {
		return nil, err
	}
	session, err := openSessionUnder(state, job.Session)
	return session, errors.Join(err, state.Close())
}

func openSessionUnder(state *os.Root, session string) (*os.Root, error) {
	condensed, err := openPrivateDir(state, condenseDir)
	if err != nil {
		return nil, err
	}
	opened, err := openPrivateDir(condensed, control.SafeSessionName(session))
	return opened, errors.Join(err, condensed.Close())
}

func openPrivateDir(parent *os.Root, name string) (*os.Root, error) {
	if err := parent.Mkdir(name, dirMode); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, err
	}
	info, err := parent.Lstat(name)
	if err != nil {
		return nil, err
	}
	if info.Mode()&fs.ModeSymlink != 0 || !info.IsDir() {
		return nil, fmt.Errorf("%s: %w", name, errNotADirectory)
	}
	dir, err := parent.OpenRoot(name)
	if err != nil {
		return nil, err
	}
	if err := tightenOpenedDir(dir); err != nil {
		return nil, errors.Join(err, dir.Close())
	}
	return dir, nil
}

func tightenOpenedDir(dir *os.Root) error {
	info, err := dir.Stat(".")
	if err != nil {
		return err
	}
	if info.Mode().Perm() == dirMode {
		return nil
	}
	return dir.Chmod(".", dirMode)
}

func createRaw(dir *os.Root) (string, *os.File, error) {
	name := rawPrefix + rand.Text() + rawSuffix
	file, err := dir.OpenFile(name, os.O_RDWR|os.O_CREATE|os.O_EXCL, rawMode)
	return name, file, err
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

func show(ctx context.Context, job Job, dir *os.Root, name, path string) error {
	file, err := dir.Open(name)
	if err != nil {
		return err
	}
	out := &lineWriter{w: job.Stdout, endsLine: true}
	copyErr := copyShown(ctx, job, file, out)
	readErr := errors.Join(copyErr, file.Close())
	if readErr != nil {
		return readErr
	}
	return writeMarker(out, job, path)
}

func writeMarker(out *lineWriter, job Job, path string) error {
	if err := endLine(out); err != nil {
		return err
	}
	_, err := fmt.Fprintln(out, job.Marker(path))
	return err
}

func endLine(out *lineWriter) error {
	if out.endsLine {
		return nil
	}
	_, err := fmt.Fprintln(out)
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
		return copyOversized(job, file, out, limit)
	}
	return copyFiltered(ctx, job, file, out)
}

func copyOversized(job Job, file *os.File, out *lineWriter, limit int64) error {
	if _, err := io.Copy(out, file); err != nil {
		return err
	}
	if err := endLine(out); err != nil {
		return err
	}
	_, err := fmt.Fprintln(out, job.Skipped(limit))
	return err
}

func copyFiltered(ctx context.Context, job Job, file *os.File, out *lineWriter) error {
	if job.Binary != "" && job.Filter != "" {
		if filtered, ok := Pipe(ctx, job.Binary, job.Filter, file); ok {
			_, err := out.Write(filtered)
			return err
		}
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			return err
		}
	}
	_, err := io.Copy(out, file)
	return err
}

type lineWriter struct {
	w        io.Writer
	endsLine bool
}

func (l *lineWriter) Write(chunk []byte) (int, error) {
	written, err := l.w.Write(chunk)
	if written > 0 {
		l.endsLine = chunk[written-1] == '\n'
	}
	return written, err
}

func prune(dir *os.Root, keep int) {
	entries, err := fs.ReadDir(dir.FS(), ".")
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
		if removeErr := dir.Remove(stale.Name()); removeErr != nil {
			slog.Warn("stale condensed output not removed", "file", stale.Name(), "err", removeErr)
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
