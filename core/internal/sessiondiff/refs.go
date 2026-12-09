package sessiondiff

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strings"

	"github.com/Herrscherd/herrscher/core/gitenv"
)

// Head returns the commit HEAD points to in the worktree at dir.
func Head(ctx context.Context, dir string) (string, error) {
	return gitOutput(ctx, dir, "rev-parse", "HEAD")
}

// Branch returns the branch checked out in the worktree at dir, or "" when HEAD is detached.
func Branch(ctx context.Context, dir string) (string, error) {
	out, found, err := probe(ctx, dir, "symbolic-ref", "--quiet", "--short", "HEAD")
	if err != nil || !found {
		return "", err
	}
	return out, nil
}

// Merged reports whether the commit HEAD points to in dir is reachable from base.
func Merged(ctx context.Context, dir, base string) (bool, error) {
	_, reachable, err := probe(ctx, dir, "merge-base", "--is-ancestor", "HEAD", gitenv.EndOfOptions, base)
	return reachable, err
}

func probe(ctx context.Context, dir string, args ...string) (string, bool, error) {
	cmd := gitCommand(ctx, dir, nil, args...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		return strings.TrimSpace(stdout.String()), true, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 1 {
		return "", false, nil
	}
	return "", false, fmt.Errorf("%w: git %s: %s", ErrGit, args[0], strings.TrimSpace(stderr.String()))
}
