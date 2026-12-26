// Package turnsummary measures what one turn changed in its worktree.
package turnsummary

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/gitenv"
)

const (
	readLimit = 2 * time.Second
	emptyTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

	statusPrefix = len("XY ")
)

// Mark records the state of a worktree when a turn starts, to tell what the turn changed.
type Mark struct {
	dir     string
	started time.Time
	head    string
	dirty   map[string]stamp
	ok      bool
}

type stamp struct {
	size     int64
	modified int64
}

type change struct {
	path      string
	untracked bool
}

// Begin records the worktree dir at the start of a turn; an unreadable worktree yields a mark without file counts.
func Begin(ctx context.Context, dir string) Mark {
	mark := Mark{dir: dir, started: time.Now()}
	if dir == "" {
		return mark
	}
	ctx, cancel := bounded(ctx)
	defer cancel()
	changes, err := status(ctx, dir)
	if err != nil {
		return mark
	}
	mark.head = head(ctx, dir)
	mark.dirty = make(map[string]stamp, len(changes))
	for index := range changes {
		mark.dirty[changes[index].path] = stampOf(dir, changes[index].path)
	}
	mark.ok = true
	return mark
}

// Finish summarizes the turn that ended at ended, with the tests verdict given, reading only local git state within a bounded delay.
func (m Mark) Finish(ctx context.Context, ended time.Time, tests contracts.TestsVerdict) contracts.TurnSummary {
	duration := ended.Sub(m.started).Milliseconds()
	summary := contracts.TurnSummary{DurationMs: &duration, Tests: tests}
	if m.dir == "" {
		return summary
	}
	ctx, cancel := bounded(ctx)
	defer cancel()
	changes, err := status(ctx, m.dir)
	if err != nil {
		return summary
	}
	summary.ReadyToPush = readyToPush(ctx, m.dir, changes)
	if !m.ok {
		return summary
	}
	if files, err := m.changedFiles(ctx, changes); err == nil {
		summary.Files = &files
	}
	return summary
}

func (m Mark) changedFiles(ctx context.Context, changes []change) (int, error) {
	base := m.head
	if base == "" {
		base = emptyTree
	}
	tracked, err := names(ctx, m.dir, "diff", "--no-renames", "--name-only", "-z", base)
	if err != nil {
		return 0, err
	}
	candidates := make(map[string]bool, len(tracked)+len(changes))
	for _, path := range tracked {
		candidates[path] = true
	}
	for index := range changes {
		if changes[index].untracked {
			candidates[changes[index].path] = true
		}
	}
	count := 0
	for path := range candidates {
		if before, dirty := m.dirty[path]; dirty && before == stampOf(m.dir, path) {
			continue
		}
		count++
	}
	return count, nil
}

func readyToPush(ctx context.Context, dir string, changes []change) bool {
	if len(changes) > 0 {
		return false
	}
	if _, err := gitenv.CommandIn(ctx, dir, "symbolic-ref", "-q", "HEAD").Output(); err != nil {
		return false
	}
	if _, err := gitenv.CommandIn(ctx, dir, "config", "--get", "remote.origin.url").Output(); err != nil {
		return false
	}
	out, err := gitenv.CommandIn(ctx, dir, "rev-list", "--count", "HEAD", "--not", "--remotes").Output()
	if err != nil {
		return false
	}
	unpushed, err := strconv.Atoi(strings.TrimSpace(string(out)))
	return err == nil && unpushed > 0
}

func status(ctx context.Context, dir string) ([]change, error) {
	out, err := gitenv.CommandIn(ctx, dir, "--no-optional-locks", "status", "--porcelain=v1", "-z", "--untracked-files=all").Output()
	if err != nil {
		return nil, err
	}
	fields := strings.Split(string(out), "\x00")
	var changes []change
	for index := 0; index < len(fields); index++ {
		field := fields[index]
		if len(field) <= statusPrefix {
			continue
		}
		code := field[:2]
		changes = append(changes, change{path: field[statusPrefix:], untracked: code == "??"})
		if code[0] == 'R' || code[0] == 'C' {
			index++
		}
	}
	return changes, nil
}

func names(ctx context.Context, dir string, args ...string) ([]string, error) {
	out, err := gitenv.CommandIn(ctx, dir, append([]string{"--no-optional-locks"}, args...)...).Output()
	if err != nil {
		return nil, err
	}
	var paths []string
	for path := range strings.SplitSeq(string(out), "\x00") {
		if path != "" {
			paths = append(paths, path)
		}
	}
	return paths, nil
}

func head(ctx context.Context, dir string) string {
	out, err := gitenv.CommandIn(ctx, dir, "rev-parse", "-q", "--verify", "HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func stampOf(dir, path string) stamp {
	info, err := os.Lstat(filepath.Join(dir, path))
	if err != nil {
		return stamp{size: -1}
	}
	return stamp{size: info.Size(), modified: info.ModTime().UnixNano()}
}

func bounded(ctx context.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(ctx), readLimit)
}
