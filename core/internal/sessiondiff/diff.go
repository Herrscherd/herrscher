// Package sessiondiff computes the bounded diff of a session worktree against its base branch.
package sessiondiff

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/gitref"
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

// ErrStaleBase reports that origin's default branch names no commit, so no base is trusted in its place.
var ErrStaleBase = errors.New("origin default branch names no commit")

// ErrGit reports that a git command failed; the wrapped text carries its stderr.
var ErrGit = errors.New("git command failed")

// ErrDiffShape reports that git output does not line up file by file.
var ErrDiffShape = errors.New("unexpected git diff output")

// ErrHeadMoved reports that HEAD kept moving while the diff was read, so no single commit describes it.
var ErrHeadMoved = errors.New("head moved while the diff was read")

var errHeadWindowMoved = errors.New("head moved inside the read window")

const maxHeadReads = 3

// Limits bounds the patch text and the file count returned by Diff.
type Limits struct {
	FilePatchBytes  int
	TotalPatchBytes int
	MaxFiles        int
}

const (
	defaultFilePatchBytes  = 64 << 10
	defaultTotalPatchBytes = 512 << 10
	defaultMaxFiles        = 1000
	binarySniffBytes       = 8000
	numstatFields          = 3
	gitDifferencesExit     = 1
)

// DefaultLimits is the budget used by the session verbs.
func DefaultLimits() Limits {
	return Limits{FilePatchBytes: defaultFilePatchBytes, TotalPatchBytes: defaultTotalPatchBytes, MaxFiles: defaultMaxFiles}
}

// Summary is the file list and totals of a diff, without any patch text.
type Summary struct {
	Base    string        `json:"base"`
	Head    string        `json:"head"`
	HeadSHA string        `json:"headSha,omitempty"`
	Files   []FileSummary `json:"files"`
	Totals  Totals        `json:"totals"`
}

// FileSummary is one changed path with its status and line counts.
type FileSummary struct {
	Path    string `json:"path"`
	Status  Status `json:"status"`
	Added   int    `json:"added"`
	Removed int    `json:"removed"`
}

// Changes is the diff of a worktree against the merge base with its base branch.
type Changes struct {
	Base      string `json:"base"`
	MergeBase string `json:"mergeBase"`
	Head      string `json:"head"`
	HeadSHA   string `json:"headSha,omitempty"`
	Files     []File `json:"files"`
	Totals    Totals `json:"totals"`
	Truncated bool   `json:"truncated"`
}

// File is one changed path with its line counts and bounded patch.
type File struct {
	Path        string `json:"path"`
	OldPath     string `json:"oldPath,omitempty"`
	Status      Status `json:"status"`
	Binary      bool   `json:"binary"`
	Added       int    `json:"added"`
	Removed     int    `json:"removed"`
	Patch       string `json:"patch"`
	Truncated   bool   `json:"truncated"`
	Fingerprint string `json:"fingerprint,omitempty"`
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

type statusRecord struct {
	status  Status
	path    string
	oldPath string
}

// Diff compares the working tree at dir, uncommitted changes included, with the merge base of HEAD and base, or with the repository's base branch when base is empty. It writes nothing into the repository.
func Diff(ctx context.Context, dir, base string, limits Limits) (Changes, error) {
	return diffPausing(ctx, dir, base, limits, pauseNowhere)
}

func diffPausing(ctx context.Context, dir, base string, limits Limits, pause func()) (Changes, error) {
	return compare(ctx, dir, base, limits, true, pause)
}

func pauseNowhere() {}

// Summarize is Diff without any patch text: the same files, line counts and totals, built without running a patch diff or fingerprinting a file.
func Summarize(ctx context.Context, dir, base string) (Summary, error) {
	changes, err := compare(ctx, dir, base, DefaultLimits(), false, pauseNowhere)
	if err != nil {
		return Summary{}, err
	}
	return summaryOf(changes), nil
}

func compare(ctx context.Context, dir, base string, limits Limits, withPatches bool, pause func()) (Changes, error) {
	if _, err := gitOutput(ctx, dir, "rev-parse", "--is-inside-work-tree"); err != nil {
		return Changes{}, err
	}
	return diffWithHeadWindow(ctx, dir, base, limits, withPatches, pause)
}

func diffWithHeadWindow(ctx context.Context, dir, requested string, limits Limits, withPatches bool, pause func()) (Changes, error) {
	base, err := resolveBase(ctx, dir, requested)
	if err != nil {
		return Changes{}, err
	}
	mergeBase, err := mergeBaseWith(ctx, dir, base)
	if err != nil {
		return Changes{}, err
	}
	for range maxHeadReads {
		changes, err := readWindow(ctx, dir, base, mergeBase, limits, withPatches, pause)
		if !errors.Is(err, errHeadWindowMoved) {
			return changes, err
		}
	}
	return Changes{}, ErrHeadMoved
}

func readWindow(ctx context.Context, dir, base, mergeBase string, limits Limits, withPatches bool, pause func()) (Changes, error) {
	head, err := Head(ctx, dir)
	if err != nil {
		return Changes{}, err
	}
	clean, err := worktreeClean(ctx, dir)
	if err != nil {
		return Changes{}, err
	}
	changes, err := readChangesWithIsolatedIndex(ctx, dir, base, mergeBase, head, limits, withPatches)
	if err != nil {
		return Changes{}, err
	}
	pause()
	after, err := Head(ctx, dir)
	if err != nil {
		return Changes{}, err
	}
	if after != head {
		return Changes{}, errHeadWindowMoved
	}
	if clean {
		changes.HeadSHA = head
	}
	return changes, nil
}

func readChangesWithIsolatedIndex(ctx context.Context, dir, base, mergeBase, head string, limits Limits, withPatches bool) (Changes, error) {
	indexEnv, releaseIndex, err := isolatedIndex(ctx, dir)
	if err != nil {
		return Changes{}, err
	}
	changes, err := readChanges(ctx, dir, base, mergeBase, head, limits, indexEnv, withPatches)
	return changes, errors.Join(err, releaseIndex())
}

func worktreeClean(ctx context.Context, dir string) (bool, error) {
	out, err := gitRaw(ctx, dir, "status", "--porcelain", "--untracked-files=all")
	if err != nil {
		return false, err
	}
	return strings.TrimSpace(out) == "", nil
}

func readChanges(ctx context.Context, dir, base, mergeBase, head string, limits Limits, indexEnv []string, withPatches bool) (Changes, error) {
	tracked, trackedCapped, err := readTracked(ctx, dir, mergeBase, limits.MaxFiles, indexEnv)
	if err != nil {
		return Changes{}, err
	}
	paths, untrackedCapped, err := listUntracked(ctx, dir, max(0, limits.MaxFiles-len(tracked)))
	if err != nil {
		return Changes{}, err
	}
	budget := newPatchBudget(limits, withPatches)
	err = readTrackedPatches(ctx, dir, mergeBase, tracked, budget, indexEnv)
	if err != nil {
		return Changes{}, err
	}
	assignTrackedFingerprints(dir, tracked)
	untracked, err := untrackedFiles(ctx, dir, paths, budget)
	if err != nil {
		return Changes{}, err
	}
	if err := assignUntrackedFingerprints(ctx, dir, untracked); err != nil {
		return Changes{}, err
	}
	all := slices.Concat(tracked, untracked)
	changes := summarize(base, mergeBase, head, all)
	changes.Truncated = changes.Truncated || trackedCapped || untrackedCapped
	return changes, nil
}

// ResolveBase returns the base branch of the repository at dir: origin's default branch when it names a commit, else main, else master. An origin default branch that names no commit is refused with ErrStaleBase, never replaced.
func ResolveBase(ctx context.Context, dir string) (string, error) {
	origin, bound, err := probe(ctx, dir, "symbolic-ref", "--quiet", "--short", "refs/remotes/origin/HEAD")
	if err != nil {
		return "", err
	}
	if bound {
		if err := gitref.CheckBase(origin); err != nil {
			return "", err
		}
		if !isCommit(ctx, dir, origin) {
			return "", ErrStaleBase
		}
		return origin, nil
	}
	for _, candidate := range []string{"main", "master"} {
		if isCommit(ctx, dir, "refs/heads/"+candidate) {
			return candidate, nil
		}
	}
	return "", ErrNoBase
}

func isCommit(ctx context.Context, dir, rev string) bool {
	_, err := gitOutput(ctx, dir, "rev-parse", "--verify", "--quiet", rev+"^{commit}")
	return err == nil
}

func resolveBase(ctx context.Context, dir, requested string) (string, error) {
	if requested == "" {
		return ResolveBase(ctx, dir)
	}
	if err := gitref.CheckBase(requested); err != nil {
		return "", err
	}
	return requested, nil
}

func trackedDiffArgs(mergeBase string, extra ...string) []string {
	args := []string{"diff", "-M", "--no-color", "--full-index"}
	args = append(args, extra...)
	return append(args, mergeBase)
}

func readTracked(ctx context.Context, dir, mergeBase string, maxFiles int, env []string) ([]File, bool, error) {
	stats, capped, err := readNumstat(ctx, dir, mergeBase, maxFiles, env)
	if err != nil {
		return nil, false, err
	}
	statuses, _, err := readStatuses(ctx, dir, mergeBase, maxFiles, env)
	if err != nil {
		return nil, false, err
	}
	files, err := joinFiles(stats, statuses)
	return files, capped, err
}

func readNumstat(ctx context.Context, dir, mergeBase string, maxFiles int, env []string) ([]fileStat, bool, error) {
	stream, err := startStream(ctx, dir, env, trackedDiffArgs(mergeBase, "--numstat", "-z")...)
	if err != nil {
		return nil, false, err
	}
	scanner := newNULScanner(stream.out)
	stats, capped, err := collectRecords(scanner, maxFiles, parseNumstatRecord)
	err = stream.finish(capped || err != nil, err)
	return stats, capped, err
}

func readStatuses(ctx context.Context, dir, mergeBase string, maxFiles int, env []string) ([]statusRecord, bool, error) {
	stream, err := startStream(ctx, dir, env, trackedDiffArgs(mergeBase, "--name-status", "-z")...)
	if err != nil {
		return nil, false, err
	}
	scanner := newNULScanner(stream.out)
	records, capped, err := collectRecords(scanner, maxFiles, parseStatusRecord)
	err = stream.finish(capped || err != nil, err)
	return records, capped, err
}

func parseNumstatRecord(token string, scanner *bufio.Scanner) (fileStat, error) {
	fields := strings.SplitN(token, "\t", numstatFields)
	if len(fields) != numstatFields {
		return fileStat{}, fmt.Errorf("%w: numstat record %q", ErrDiffShape, token)
	}
	stat := fileStat{
		binary:  fields[0] == "-",
		added:   countField(fields[0]),
		removed: countField(fields[1]),
		path:    fields[2],
	}
	if fields[2] != "" {
		return stat, nil
	}
	oldPath, okOld := nextToken(scanner)
	newPath, okNew := nextToken(scanner)
	if !okOld || !okNew {
		return fileStat{}, fmt.Errorf("%w: truncated rename record", ErrDiffShape)
	}
	stat.oldPath, stat.path = oldPath, newPath
	return stat, nil
}

func countField(field string) int {
	count, err := strconv.Atoi(field)
	if err != nil {
		return 0
	}
	return count
}

func parseStatusRecord(code string, scanner *bufio.Scanner) (statusRecord, error) {
	if code[0] == 'R' || code[0] == 'C' {
		oldPath, okOld := nextToken(scanner)
		newPath, okNew := nextToken(scanner)
		if !okOld || !okNew {
			return statusRecord{}, fmt.Errorf("%w: truncated rename status", ErrDiffShape)
		}
		return statusRecord{status: StatusRenamed, oldPath: oldPath, path: newPath}, nil
	}
	path, ok := nextToken(scanner)
	if !ok {
		return statusRecord{}, fmt.Errorf("%w: missing path for status %q", ErrDiffShape, code)
	}
	return statusRecord{status: statusOf(code[0]), path: path}, nil
}

func statusOf(code byte) Status {
	switch code {
	case 'A':
		return StatusAdded
	case 'D':
		return StatusDeleted
	default:
		return StatusModified
	}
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

func listUntracked(ctx context.Context, dir string, room int) ([]string, bool, error) {
	stream, err := startStream(ctx, dir, nil, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, false, err
	}
	scanner := newNULScanner(stream.out)
	paths, capped, err := collectRecords(scanner, room, parsePathRecord)
	err = stream.finish(capped || err != nil, err)
	return paths, capped, err
}

func parsePathRecord(token string, _ *bufio.Scanner) (string, error) {
	return token, nil
}

func untrackedFiles(ctx context.Context, dir string, paths []string, budget *patchBudget) ([]File, error) {
	files := make([]File, 0, len(paths))
	for _, path := range paths {
		file, err := untrackedFile(ctx, dir, path, budget)
		if err != nil {
			return nil, err
		}
		files = append(files, file)
	}
	return files, nil
}

func untrackedFile(ctx context.Context, dir, path string, budget *patchBudget) (File, error) {
	file := File{Path: path, Status: StatusAdded}
	full := filepath.Join(dir, path)
	info, err := os.Lstat(full)
	if err != nil {
		return File{}, fmt.Errorf("stat untracked file: %w", err)
	}
	if !info.Mode().IsRegular() {
		return file, nil
	}
	bound := budget.limits.FilePatchBytes
	if info.Size() > int64(bound) {
		file.Truncated = true
		return file, nil
	}
	content, err := readBounded(full, bound)
	if err != nil {
		return File{}, fmt.Errorf("read untracked file: %w", err)
	}
	if len(content) > bound {
		file.Truncated = true
		return file, nil
	}
	if isBinary(content) {
		file.Binary = true
		return file, nil
	}
	file.Added = countLines(content)
	if !budget.withPatches {
		return file, nil
	}
	if budget.allowance(0) == 0 {
		file.Truncated = hasContent(file)
		return file, nil
	}
	patch, err := untrackedPatch(ctx, dir, path)
	if err != nil {
		return File{}, err
	}
	budget.assign(&file, patch)
	return file, nil
}

func readBounded(path string, bound int) ([]byte, error) {
	handle, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	content, readErr := io.ReadAll(io.LimitReader(handle, int64(bound)+1))
	closeErr := handle.Close()
	return content, errors.Join(readErr, closeErr)
}

func isBinary(content []byte) bool {
	return bytes.IndexByte(content[:min(len(content), binarySniffBytes)], 0) >= 0
}

func countLines(content []byte) int {
	lines := bytes.Count(content, []byte("\n"))
	if len(content) > 0 && content[len(content)-1] != '\n' {
		lines++
	}
	return lines
}

func untrackedPatch(ctx context.Context, dir, path string) (string, error) {
	return gitRawAllowing(ctx, dir, gitDifferencesExit, "diff", "--no-index", "--no-color", "--full-index", "--", os.DevNull, path)
}

func summaryOf(changes Changes) Summary {
	files := make([]FileSummary, 0, len(changes.Files))
	for _, file := range changes.Files {
		files = append(files, FileSummary{Path: file.Path, Status: file.Status, Added: file.Added, Removed: file.Removed})
	}
	return Summary{Base: changes.Base, Head: changes.Head, HeadSHA: changes.HeadSHA, Files: files, Totals: changes.Totals}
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

const (
	indexFileName = "index"
	indexFileMode = 0o600
)

func isolatedIndex(ctx context.Context, dir string) ([]string, func() error, error) {
	indexPath, err := gitOutput(ctx, dir, "rev-parse", "--git-path", indexFileName)
	if err != nil {
		return nil, nil, err
	}
	if !filepath.IsAbs(indexPath) {
		indexPath = filepath.Join(dir, indexPath)
	}
	scratch, err := os.MkdirTemp("", "sessiondiff-index-")
	if err != nil {
		return nil, nil, fmt.Errorf("create index scratch directory: %w", err)
	}
	release := func() error { return os.RemoveAll(scratch) }
	copyPath := filepath.Join(scratch, indexFileName)
	if err := copyIndex(indexPath, copyPath); err != nil {
		return nil, nil, errors.Join(err, release())
	}
	return []string{"GIT_INDEX_FILE=" + copyPath}, release, nil
}

func copyIndex(source, destination string) error {
	content, err := os.ReadFile(source)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read git index: %w", err)
	}
	if err := os.WriteFile(destination, content, indexFileMode); err != nil {
		return fmt.Errorf("copy git index: %w", err)
	}
	return keepIndexTimestamp(source, destination)
}

func keepIndexTimestamp(source, destination string) error {
	info, err := os.Stat(source)
	if err != nil {
		return fmt.Errorf("stat git index: %w", err)
	}
	if err := os.Chtimes(destination, info.ModTime(), info.ModTime()); err != nil {
		return fmt.Errorf("keep git index timestamp: %w", err)
	}
	return nil
}

func mergeBaseWith(ctx context.Context, dir, base string) (string, error) {
	return gitOutput(ctx, dir, "merge-base", "HEAD", gitenv.EndOfOptions, base)
}
