package agent

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
)

// FileState is what a provider file of a worktree holds against what its session would write, ordered by severity.
type FileState int

const (
	FileCurrent FileState = iota + 1
	FileStale
	FileConsent
	FileFailed
)

// FileLook is the state of one provider file of a worktree, and whether git tracks it there.
type FileLook struct {
	Rel     string
	Tracked bool
	State   FileState
}

// SessionFile is the look at the provider file of one backend kind for a session on this machine.
type SessionFile struct {
	Kind string
	Look FileLook
}

// LookAtFile compares the provider file rel of worktree with the content its session would write, without writing anything. A file that cannot be read, or whose footprint does not match, is failed; a tracked file with a question open is waiting for consent; a file that differs from expected is stale.
func LookAtFile(ctx context.Context, worktree, rel string, expected []byte, questions *TrackedQuestions) FileLook {
	look := FileLook{Rel: rel, State: FileFailed}
	tracked, err := trackedProviderFiles(ctx, worktree, []string{rel})
	if err != nil {
		return look
	}
	current, err := readProviderFile(worktree, rel)
	if err != nil {
		return look
	}
	look.Tracked = len(tracked) > 0
	switch {
	case look.Tracked && questions.Pending(worktree, tracked[0].name):
		look.State = FileConsent
	case !bytes.Equal(current, expected):
		look.State = FileStale
	default:
		look.State = FileCurrent
	}
	return look
}

func readProviderFile(worktree, rel string) ([]byte, error) {
	var content []byte
	err := withExistingHome(worktree, func(home homeFS) error {
		recorded, err := readFootprints(home)
		if err != nil {
			return err
		}
		if err := checkFootprint(home, rel, recorded, nil); err != nil {
			return err
		}
		content, err = home.read(rel)
		if errors.Is(err, fs.ErrNotExist) {
			content, err = nil, nil
		}
		return err
	})
	return content, err
}

func withExistingHome(dir string, use func(homeFS) error) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return fmt.Errorf("open %s: %w", dir, err)
	}
	return errors.Join(use(homeFS{root: root}), root.Close())
}
