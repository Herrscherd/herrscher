package skillrepo

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/Herrscherd/herrscher/core/gitenv"
)

// The limits of one checkout: the time a clone may take, and how many files and bytes its working tree may hold.
const (
	CloneTimeout = 2 * time.Minute
	MaxRepoFiles = 4096
	MaxRepoBytes = 64 << 20
)

// ErrCheckout and ErrRepoTooLarge are the reasons a checkout is refused, without the output of git.
var (
	ErrCheckout     = errors.New("the repository could not be read")
	ErrRepoTooLarge = errors.New("the repository is larger than a followed repository may be")
)

// Fetch copies the branch or tag ref of origin into the empty directory dir with a shallow clone, without submodules, hooks or large files, and returns the commit read. The git metadata is removed, so the copy holds only the working tree.
func Fetch(ctx context.Context, origin, ref, dir string) (string, error) {
	if err := CheckOrigin(origin); err != nil {
		return "", err
	}
	if err := CheckRef(ref); err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, CloneTimeout)
	defer cancel()
	args := []string{"clone", "--depth", "1", "--no-tags", "--no-recurse-submodules", "--single-branch", "--quiet"}
	if ref != "" {
		args = append(args, "--branch", ref)
	}
	args = append(args, "--", origin, dir)
	if err := runGit(ctx, gitenv.Command(ctx, args...)); err != nil {
		return "", err
	}
	commit, err := commitOf(ctx, dir)
	if err != nil {
		return "", err
	}
	if err := os.RemoveAll(filepath.Join(dir, ".git")); err != nil {
		return "", err
	}
	if err := checkSize(dir); err != nil {
		return "", err
	}
	return commit, nil
}

func runGit(ctx context.Context, cmd *exec.Cmd) error {
	cmd.Env = append(cmd.Env, gitenv.NonInteractive, "GIT_LFS_SKIP_SMUDGE=1")
	gitenv.Untraced(cmd)
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("%w: %w", ErrCheckout, ctx.Err())
		}
		return ErrCheckout
	}
	return nil
}

func commitOf(ctx context.Context, dir string) (string, error) {
	cmd := gitenv.CommandIn(ctx, dir, "rev-parse", "--verify", "HEAD")
	out, err := cmd.Output()
	if err != nil {
		return "", ErrCheckout
	}
	commit := string(trimNewline(out))
	if commit == "" {
		return "", ErrCheckout
	}
	return commit, nil
}

func trimNewline(out []byte) []byte {
	for len(out) > 0 && (out[len(out)-1] == '\n' || out[len(out)-1] == '\r') {
		out = out[:len(out)-1]
	}
	return out
}

func checkSize(dir string) error {
	var files int
	var bytes int64
	err := filepath.WalkDir(dir, func(_ string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		files++
		bytes += info.Size()
		if files > MaxRepoFiles || bytes > MaxRepoBytes {
			return ErrRepoTooLarge
		}
		return nil
	})
	return err
}
