package skillrepo

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/sshpolicy"
)

const sizeWatchInterval = 20 * time.Millisecond

// ErrCheckout and ErrRepoTooLarge are the reasons a checkout is refused, without the output of git.
var (
	ErrCheckout     = errors.New("the repository could not be read")
	ErrRepoTooLarge = errors.New("the repository is larger than a followed repository may be")
)

// Fetch copies the branch or tag ref of origin into the empty directory dir with a shallow clone, without submodules, hooks or large files, and returns the commit read. The clone is stopped as soon as dir, git metadata included, outgrows limits; the git metadata is then removed and the working tree alone must fit the limits.
func Fetch(parent context.Context, limits Limits, origin, ref, dir string) (string, error) {
	if err := CheckOrigin(origin); err != nil {
		return "", err
	}
	if err := CheckRef(ref); err != nil {
		return "", err
	}
	ctx, cancel := context.WithCancelCause(parent)
	defer cancel(nil)
	timer := time.AfterFunc(limits.CloneTimeout, func() { cancel(context.DeadlineExceeded) })
	defer timer.Stop()
	stopWatch := watchSize(ctx, cancel, dir, limits)
	args := []string{"clone", "--depth", "1", "--no-tags", "--no-recurse-submodules", "--single-branch", "--quiet"}
	if ref != "" {
		args = append(args, "--branch", ref)
	}
	args = append(args, "--", origin, dir)
	err := runGit(ctx, gitenv.Command(ctx, args...))
	sizeErr := stopWatch()
	if err != nil {
		return "", err
	}
	if sizeErr != nil {
		return "", sizeErr
	}
	commit, err := commitOf(parent, dir)
	if err != nil {
		return "", err
	}
	err = os.RemoveAll(filepath.Join(dir, ".git"))
	if err != nil {
		return "", err
	}
	err = checkSize(dir, limits)
	if err != nil {
		return "", err
	}
	return commit, nil
}

func watchSize(ctx context.Context, cancel context.CancelCauseFunc, dir string, limits Limits) func() error {
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(sizeWatchInterval)
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ctx.Done():
				return
			case <-ticker.C:
				if errors.Is(checkSize(dir, limits), ErrRepoTooLarge) {
					cancel(ErrRepoTooLarge)
					return
				}
			}
		}
	}()
	var once sync.Once
	return func() error {
		once.Do(func() { close(stop) })
		<-done
		return checkSize(dir, limits)
	}
}

func runGit(ctx context.Context, cmd *exec.Cmd) error {
	cmd.Env = append(cmd.Env, gitenv.NonInteractive, "GIT_LFS_SKIP_SMUDGE=1")
	if !slices.ContainsFunc(cmd.Env, isSSHCommandSetting) {
		cmd.Env = append(cmd.Env, "GIT_SSH_COMMAND="+sshpolicy.GitCommand())
	}
	gitenv.Untraced(cmd)
	if err := cmd.Run(); err != nil {
		if ctx.Err() != nil {
			return fmt.Errorf("%w: %w", ErrCheckout, context.Cause(ctx))
		}
		return ErrCheckout
	}
	return nil
}

func isSSHCommandSetting(setting string) bool {
	return strings.HasPrefix(setting, "GIT_SSH_COMMAND=")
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

func checkSize(dir string, limits Limits) error {
	var files int
	var bytes int64
	return filepath.WalkDir(dir, func(_ string, entry fs.DirEntry, err error) error {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if err != nil {
			return err
		}
		files++
		bytes += info.Size()
		if files > limits.MaxFiles || bytes > limits.MaxBytes {
			return ErrRepoTooLarge
		}
		return nil
	})
}
