package sessiondiff

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"
)

// MaxCommits bounds the number of commits one [Commits] answer lists; past it the answer is marked truncated.
const MaxCommits = 500

const (
	commitFormat       = "%H%x00%h%x00%aI%x00%<(256,trunc)%an%x00%<(1024,trunc)%s"
	commitFieldSep     = "\x00"
	commitFields       = 5
	commitAbbreviation = "--abbrev=7"
)

// Commit is one commit of a session branch above the merge base with its base branch.
type Commit struct {
	SHA        string    `json:"sha"`
	ShortSHA   string    `json:"shortSha"`
	Subject    string    `json:"subject"`
	Author     string    `json:"author"`
	AuthoredAt time.Time `json:"authoredAt"`
}

// CommitList is the commits between the merge base of HEAD and its base branch and HEAD, newest first, bounded by [MaxCommits].
type CommitList struct {
	Base      string   `json:"base"`
	MergeBase string   `json:"mergeBase"`
	Head      string   `json:"head"`
	Total     int      `json:"total"`
	Commits   []Commit `json:"commits"`
	Truncated bool     `json:"truncated"`
}

// Commits lists the commits of the worktree at dir above the merge base with base, or with the repository's base branch when base is empty, and writes nothing into the repository.
func Commits(ctx context.Context, dir, base string) (CommitList, error) {
	return commitsUpTo(ctx, dir, base, MaxCommits)
}

func commitsUpTo(ctx context.Context, dir, base string, limit int) (CommitList, error) {
	if _, err := gitOutput(ctx, dir, "rev-parse", "--is-inside-work-tree"); err != nil {
		return CommitList{}, err
	}
	resolved, err := resolveBase(ctx, dir, base)
	if err != nil {
		return CommitList{}, err
	}
	mergeBase, err := mergeBaseWith(ctx, dir, resolved)
	if err != nil {
		return CommitList{}, err
	}
	head, err := gitOutput(ctx, dir, "rev-parse", "HEAD")
	if err != nil {
		return CommitList{}, err
	}
	rangeArg := mergeBase + ".." + head
	total, err := countCommits(ctx, dir, rangeArg)
	if err != nil {
		return CommitList{}, err
	}
	listed, err := readCommits(ctx, dir, rangeArg, limit)
	if err != nil {
		return CommitList{}, err
	}
	if listed == nil {
		listed = []Commit{}
	}
	return CommitList{Base: resolved, MergeBase: mergeBase, Head: head, Total: total, Commits: listed, Truncated: total > len(listed)}, nil
}

func countCommits(ctx context.Context, dir, rangeArg string) (int, error) {
	out, err := gitOutput(ctx, dir, "rev-list", "--count", rangeArg)
	if err != nil {
		return 0, err
	}
	count, err := strconv.Atoi(out)
	if err != nil {
		return 0, fmt.Errorf("%w: commit count %q", ErrDiffShape, out)
	}
	return count, nil
}

func readCommits(ctx context.Context, dir, rangeArg string, limit int) ([]Commit, error) {
	stream, err := startStream(ctx, dir, nil, "log", commitAbbreviation, "--format="+commitFormat, rangeArg)
	if err != nil {
		return nil, err
	}
	scanner := newLineScanner(stream.out)
	commits, capped, err := collectRecords(scanner, limit, parseCommitRecord)
	err = stream.finish(capped || err != nil, err)
	return commits, err
}

func newLineScanner(out io.Reader) *bufio.Scanner {
	scanner := bufio.NewScanner(out)
	scanner.Buffer(make([]byte, 0, readerBufferBytes), maxRecordBytes)
	return scanner
}

func parseCommitRecord(line string, _ *bufio.Scanner) (Commit, error) {
	fields := strings.Split(line, commitFieldSep)
	if len(fields) != commitFields {
		return Commit{}, fmt.Errorf("%w: commit record %q", ErrDiffShape, line)
	}
	authoredAt, err := time.Parse(time.RFC3339, fields[2])
	if err != nil {
		return Commit{}, fmt.Errorf("%w: commit date %q: %w", ErrDiffShape, fields[2], err)
	}
	return Commit{
		SHA:        fields[0],
		ShortSHA:   fields[1],
		AuthoredAt: authoredAt,
		Author:     strings.TrimRight(fields[3], " "),
		Subject:    strings.TrimRight(fields[4], " "),
	}, nil
}
