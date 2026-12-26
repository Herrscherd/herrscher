package sessiongit

import (
	"context"
	"errors"
	"path"
	"path/filepath"
	"strings"

	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
)

const (
	// CommitMessageLimit is the most bytes the message of a commit may have.
	CommitMessageLimit = 4096

	wholeCheckout = "."
	summaryFormat = "--format=%h%x00%s"
	diffChanged   = 1
)

var (
	// ErrCommitEmpty reports a commit without a message.
	ErrCommitEmpty = errors.New("the commit has no message")
	// ErrCommitTooLong reports a message longer than CommitMessageLimit.
	ErrCommitTooLong = errors.New("the commit message is too long")
	// ErrCommitScope reports a commit that names both every change and some files, or neither.
	ErrCommitScope = errors.New("a commit takes either every change or named files")
	// ErrCommitPath reports a file that is not a plain path inside the checkout.
	ErrCommitPath = errors.New("the path is not a file of the checkout")
	// ErrCommitNothing reports a scope without a change.
	ErrCommitNothing = errors.New("there is nothing to commit")
	// ErrCommitFailed reports a commit git could not make.
	ErrCommitFailed = errors.New("the commit failed")
	// ErrCommitForbidden reports a commit on a branch the rules of the project protect.
	ErrCommitForbidden = errors.New("the rules of the project forbid committing on this branch")
)

// Draft is a commit to make, of every change of the checkout or of Paths only.
type Draft struct {
	Message string
	All     bool
	Paths   []string
}

// Committed is the commit that was made.
type Committed struct {
	SHA     string
	Subject string
}

// Commit makes draft in the checkout of session and leaves what is staged outside its scope as it was.
func Commit(ctx context.Context, session Session, draft Draft) (Committed, error) {
	if err := session.Present(); err != nil {
		return Committed{}, err
	}
	message, err := draft.message()
	if err != nil {
		return Committed{}, err
	}
	if forbidden := requireCommittable(ctx, session); forbidden != nil {
		return Committed{}, forbidden
	}
	pathspec, err := draft.pathspec()
	if err != nil {
		return Committed{}, err
	}
	if stageErr := stage(ctx, session.Dir, pathspec); stageErr != nil {
		return Committed{}, stageErr
	}
	args := append([]string{"-c", "user.useConfigOnly=true", "commit", "--quiet", "--only", "-m", message, "--"}, pathspec...)
	if _, err := checkout.Git(ctx, session.Dir, nil, args...); err != nil {
		return Committed{}, failure(ErrCommitFailed, err)
	}
	return lastCommit(ctx, session.Dir)
}

func (d Draft) message() (string, error) {
	message := strings.TrimSpace(d.Message)
	if message == "" {
		return "", ErrCommitEmpty
	}
	if len(message) > CommitMessageLimit {
		return "", ErrCommitTooLong
	}
	return message, nil
}

func (d Draft) pathspec() ([]string, error) {
	if d.All == (len(d.Paths) > 0) {
		return nil, ErrCommitScope
	}
	if d.All {
		return []string{wholeCheckout}, nil
	}
	pathspec := make([]string, 0, len(d.Paths))
	for _, raw := range d.Paths {
		clean, err := commitPath(raw)
		if err != nil {
			return nil, err
		}
		pathspec = append(pathspec, clean)
	}
	return pathspec, nil
}

func commitPath(raw string) (string, error) {
	if raw == "" || filepath.IsAbs(raw) || strings.HasPrefix(raw, "-") || strings.HasPrefix(raw, ":") {
		return "", ErrCommitPath
	}
	clean := path.Clean(filepath.ToSlash(raw))
	if clean == "." || clean == parentDirName || strings.HasPrefix(clean, parentDirName+"/") {
		return "", ErrCommitPath
	}
	return clean, nil
}

func requireCommittable(ctx context.Context, session Session) error {
	branch, err := session.branch(ctx)
	if err != nil {
		return err
	}
	defaults, _, err := sessiondiff.DefaultBranches(ctx, session.Dir, "")
	if err != nil {
		return err
	}
	if session.Rules.Forbids(branch, defaults...) {
		return ErrCommitForbidden
	}
	return nil
}

func stage(ctx context.Context, dir string, pathspec []string) error {
	if _, err := checkout.Git(ctx, dir, nil, append([]string{"add", "--all", "--"}, pathspec...)...); err != nil {
		return failure(ErrCommitFailed, err)
	}
	_, err := checkout.Git(ctx, dir, nil, append([]string{"diff", "--cached", "--quiet", "--"}, pathspec...)...)
	if err == nil {
		return ErrCommitNothing
	}
	if checkout.ExitedWith(err, diffChanged) {
		return nil
	}
	return failure(ErrCommitFailed, err)
}

func lastCommit(ctx context.Context, dir string) (Committed, error) {
	out, err := checkout.Git(ctx, dir, nil, "log", "--max-count=1", summaryFormat, "HEAD")
	if err != nil {
		return Committed{}, failure(ErrCommitFailed, err)
	}
	sha, subject, found := strings.Cut(out, logSep)
	if !found {
		return Committed{}, ErrCommitFailed
	}
	return Committed{SHA: sha, Subject: subject}, nil
}
