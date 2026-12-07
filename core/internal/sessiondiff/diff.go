// Package sessiondiff computes the bounded diff of a session worktree against its base branch.
package sessiondiff

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
)

// Status is the change kind of one file in a diff.
type Status string

const (
	// StatusAdded marks a file created since the base.
	StatusAdded Status = "added"
	// StatusModified marks a file whose content or mode changed.
	StatusModified Status = "modified"
	// StatusDeleted marks a file removed since the base.
	StatusDeleted Status = "deleted"
	// StatusRenamed marks a file moved since the base, possibly edited.
	StatusRenamed Status = "renamed"
)

// ErrNoBase reports that no base branch could be resolved in the repository.
var ErrNoBase = errors.New("no base branch found")

// ErrGit reports that a git command failed; the wrapped text carries its stderr.
var ErrGit = errors.New("git command failed")

// ErrDiffShape reports that git output does not line up file by file.
var ErrDiffShape = errors.New("unexpected git diff output")

// Limits bounds the patch text returned by Diff.
type Limits struct {
	FilePatchBytes  int
	TotalPatchBytes int
}

const (
	defaultFilePatchBytes  = 64 << 10
	defaultTotalPatchBytes = 512 << 10
)

// DefaultLimits is the patch budget used by the session verbs.
func DefaultLimits() Limits {
	return Limits{FilePatchBytes: defaultFilePatchBytes, TotalPatchBytes: defaultTotalPatchBytes}
}

// Changes is the diff of a worktree against the merge base with its base branch.
type Changes struct {
	Base      string `json:"base"`
	MergeBase string `json:"mergeBase"`
	Head      string `json:"head"`
	Files     []File `json:"files"`
	Totals    Totals `json:"totals"`
	Truncated bool   `json:"truncated"`
}

// File is one changed path with its line counts and bounded patch.
type File struct {
	Path      string `json:"path"`
	OldPath   string `json:"oldPath,omitempty"`
	Status    Status `json:"status"`
	Binary    bool   `json:"binary"`
	Added     int    `json:"added"`
	Removed   int    `json:"removed"`
	Patch     string `json:"patch"`
	Truncated bool   `json:"truncated"`
}

// Totals sums the line counts of every file.
type Totals struct {
	Files   int `json:"files"`
	Added   int `json:"added"`
	Removed int `json:"removed"`
}

type fileStat struct {
	path    string
	oldPath string
	binary  bool
	added   int
	removed int
}

// Diff compares the working tree at dir, uncommitted changes included, with the merge base of HEAD and the repository's base branch.
func Diff(ctx context.Context, dir string, limits Limits) (Changes, error) {
	scratch, err := os.MkdirTemp("", "herrscher-changes-")
	if err != nil {
		return Changes{}, fmt.Errorf("create scratch dir: %w", err)
	}
	changes, err := diffInScratch(ctx, dir, scratch, limits)
	return changes, errors.Join(err, os.RemoveAll(scratch))
}

func diffInScratch(ctx context.Context, dir, scratch string, limits Limits) (Changes, error) {
	if _, err := gitOutput(ctx, dir, nil, "rev-parse", "--is-inside-work-tree"); err != nil {
		return Changes{}, err
	}
	base, err := ResolveBase(ctx, dir)
	if err != nil {
		return Changes{}, err
	}
	mergeBase, err := gitOutput(ctx, dir, nil, "merge-base", "HEAD", base)
	if err != nil {
		return Changes{}, err
	}
	head, err := gitOutput(ctx, dir, nil, "rev-parse", "HEAD")
	if err != nil {
		return Changes{}, err
	}
	index := filepath.Join(scratch, "index")
	err = stageWorkingIndex(ctx, dir, index)
	if err != nil {
		return Changes{}, err
	}
	env := []string{"GIT_INDEX_FILE=" + index}
	stats, err := readNumstat(ctx, dir, env, mergeBase)
	if err != nil {
		return Changes{}, err
	}
	statuses, err := readStatuses(ctx, dir, env, mergeBase)
	if err != nil {
		return Changes{}, err
	}
	files, err := joinFiles(stats, statuses)
	if err != nil {
		return Changes{}, err
	}
	if err := readPatches(ctx, dir, env, mergeBase, files, limits); err != nil {
		return Changes{}, err
	}
	return summarize(base, mergeBase, head, files), nil
}

// ResolveBase returns the base branch of the repository at dir: origin's default branch, else main, else master.
func ResolveBase(ctx context.Context, dir string) (string, error) {
	if name, err := gitOutput(ctx, dir, nil, "symbolic-ref", "--quiet", "--short", "refs/remotes/origin/HEAD"); err == nil && name != "" {
		return name, nil
	}
	for _, candidate := range []string{"main", "master"} {
		if _, err := gitOutput(ctx, dir, nil, "rev-parse", "--verify", "--quiet", "refs/heads/"+candidate+"^{commit}"); err == nil {
			return candidate, nil
		}
	}
	return "", ErrNoBase
}

func stageWorkingIndex(ctx context.Context, dir, index string) error {
	if err := copyIndex(ctx, dir, index); err != nil {
		return err
	}
	_, err := gitOutput(ctx, dir, []string{"GIT_INDEX_FILE=" + index}, "add", "--all", "--", ".")
	return err
}

func copyIndex(ctx context.Context, dir, target string) error {
	path, err := gitOutput(ctx, dir, nil, "rev-parse", "--git-path", "index")
	if err != nil {
		return err
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(dir, path)
	}
	content, err := os.ReadFile(filepath.Clean(path))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read index: %w", err)
	}
	if err := os.WriteFile(target, content, indexFileMode); err != nil {
		return fmt.Errorf("write temporary index: %w", err)
	}
	return nil
}

func readNumstat(ctx context.Context, dir string, env []string, mergeBase string) ([]fileStat, error) {
	out, err := gitRaw(ctx, dir, env, "diff", "--cached", "-M", "--numstat", "-z", mergeBase)
	if err != nil {
		return nil, err
	}
	return parseNumstat(out)
}

const numstatFields = 3

const indexFileMode = 0o600

func parseNumstat(out string) ([]fileStat, error) {
	tokens := strings.Split(out, "\x00")
	var stats []fileStat
	for idx := 0; idx < len(tokens); idx++ {
		token := tokens[idx]
		if token == "" {
			continue
		}
		fields := strings.SplitN(token, "\t", numstatFields)
		if len(fields) != numstatFields {
			return nil, fmt.Errorf("%w: numstat record %q", ErrDiffShape, token)
		}
		stat := fileStat{binary: fields[0] == "-"}
		stat.added = countField(fields[0])
		stat.removed = countField(fields[1])
		if fields[2] != "" {
			stat.path = fields[2]
		} else {
			if idx+2 >= len(tokens) {
				return nil, fmt.Errorf("%w: truncated rename record", ErrDiffShape)
			}
			stat.oldPath = tokens[idx+1]
			stat.path = tokens[idx+2]
			idx += 2
		}
		stats = append(stats, stat)
	}
	return stats, nil
}

func countField(field string) int {
	count, err := strconv.Atoi(field)
	if err != nil {
		return 0
	}
	return count
}

type statusRecord struct {
	status  Status
	path    string
	oldPath string
}

func readStatuses(ctx context.Context, dir string, env []string, mergeBase string) ([]statusRecord, error) {
	out, err := gitRaw(ctx, dir, env, "diff", "--cached", "-M", "--name-status", "-z", mergeBase)
	if err != nil {
		return nil, err
	}
	return parseNameStatus(out)
}

func parseNameStatus(out string) ([]statusRecord, error) {
	tokens := strings.Split(out, "\x00")
	var records []statusRecord
	for idx := 0; idx < len(tokens); idx++ {
		code := tokens[idx]
		if code == "" {
			continue
		}
		switch code[0] {
		case 'R', 'C':
			if idx+2 >= len(tokens) {
				return nil, fmt.Errorf("%w: truncated rename status", ErrDiffShape)
			}
			records = append(records, statusRecord{status: StatusRenamed, oldPath: tokens[idx+1], path: tokens[idx+2]})
			idx += 2
		case 'A':
			records = append(records, statusRecord{status: StatusAdded, path: nextToken(tokens, &idx)})
		case 'D':
			records = append(records, statusRecord{status: StatusDeleted, path: nextToken(tokens, &idx)})
		default:
			records = append(records, statusRecord{status: StatusModified, path: nextToken(tokens, &idx)})
		}
	}
	return records, nil
}

func nextToken(tokens []string, idx *int) string {
	*idx++
	if *idx >= len(tokens) {
		return ""
	}
	return tokens[*idx]
}

func joinFiles(stats []fileStat, statuses []statusRecord) ([]File, error) {
	if len(stats) != len(statuses) {
		return nil, fmt.Errorf("%w: %d stats for %d statuses", ErrDiffShape, len(stats), len(statuses))
	}
	files := make([]File, 0, len(stats))
	for idx, stat := range stats {
		status := statuses[idx]
		if status.path != stat.path {
			return nil, fmt.Errorf("%w: path %q against %q", ErrDiffShape, stat.path, status.path)
		}
		files = append(files, File{
			Path:    stat.path,
			OldPath: stat.oldPath,
			Status:  status.status,
			Binary:  stat.binary,
			Added:   stat.added,
			Removed: stat.removed,
		})
	}
	return files, nil
}

func summarize(base, mergeBase, head string, files []File) Changes {
	changes := Changes{Base: base, MergeBase: mergeBase, Head: head, Files: files}
	changes.Totals.Files = len(files)
	for idx := range files {
		changes.Totals.Added += files[idx].Added
		changes.Totals.Removed += files[idx].Removed
		if files[idx].Truncated {
			changes.Truncated = true
		}
	}
	return changes
}

func gitOutput(ctx context.Context, dir string, env []string, args ...string) (string, error) {
	out, err := gitRaw(ctx, dir, env, args...)
	return strings.TrimSpace(out), err
}

func gitRaw(ctx context.Context, dir string, env []string, args ...string) (string, error) {
	cmd := gitCommand(ctx, dir, env, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return "", fmt.Errorf("%w: git %s: %s", ErrGit, args[0], strings.TrimSpace(stderr.String()))
	}
	return string(out), nil
}

func gitCommand(ctx context.Context, dir string, env []string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(append(os.Environ(), "GIT_OPTIONAL_LOCKS=0", "GIT_TERMINAL_PROMPT=0"), env...)
	return cmd
}
