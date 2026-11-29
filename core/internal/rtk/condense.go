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
)

// Job is one command the agent asked to run, condensed: its argv runs once, its complete output is kept in Dir, and the output it prints is the rtk filter of that output, followed by the path of the kept file.
type Job struct {
	Dir    string
	Binary string
	Filter string
	Argv   []string
	Keep   int
	Stdout io.Writer
	Marker func(path string) string
}

// CondensedDir is the directory a session's complete outputs are kept in, under the daemon's state directory.
func CondensedDir(partDir, session string) string {
	return filepath.Join(partDir, condenseDir, control.SafeSessionName(session))
}

// RemoveCondensed deletes the complete outputs a session kept, when the session is removed.
func RemoveCondensed(partDir, session string) error {
	return os.RemoveAll(CondensedDir(partDir, session))
}

// Run executes the job's argv once, keeps its stdout and stderr byte for byte in a 0600 file, prints the filtered output and the marker naming that file, and returns the command's exit code. When the command cannot start or its output cannot be kept, it returns an error and the command's output is not printed.
func Run(ctx context.Context, job Job) (int, error) {
	if err := os.MkdirAll(job.Dir, dirMode); err != nil {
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
	content, err := os.ReadFile(raw.Name())
	if err != nil {
		return exitUnstorable, err
	}
	if err := emit(ctx, job, content, raw.Name()); err != nil {
		return exitUnstorable, err
	}
	prune(job.Dir, job.Keep)
	return code, nil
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

func emit(ctx context.Context, job Job, content []byte, path string) error {
	shown := content
	if job.Binary != "" && job.Filter != "" {
		if filtered, ok := Pipe(ctx, job.Binary, job.Filter, content); ok {
			shown = filtered
		}
	}
	if _, err := job.Stdout.Write(shown); err != nil {
		return err
	}
	if len(shown) > 0 && !strings.HasSuffix(string(shown), "\n") {
		if _, err := fmt.Fprintln(job.Stdout); err != nil {
			return err
		}
	}
	_, err := fmt.Fprintln(job.Stdout, job.Marker(path))
	return err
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
