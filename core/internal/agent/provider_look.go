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

// The states of a provider file, from the one that needs nothing to the one that needs the operator most.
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

// ExpectedFile is the content a session would write into a provider file. Optional is a session that is served without the file, so its absence is not a difference.
type ExpectedFile struct {
	Content  []byte
	Optional bool
}

// LookAtFile compares the provider file rel of worktree with the content its session would write, without writing anything. A tracked file with a question open is waiting for consent, and one this machine never wrote is left to the repository, so it is current. Any other file that cannot be read, or whose footprint does not match, is failed, and one that differs from expected is stale.
func LookAtFile(ctx context.Context, worktree, rel string, expected ExpectedFile, questions *TrackedQuestions) FileLook {
	look := FileLook{Rel: rel, State: FileFailed}
	tracked, err := trackedProviderFiles(ctx, worktree, []string{rel})
	if err != nil {
		return look
	}
	look.Tracked = len(tracked) > 0
	if look.Tracked && questions.Pending(worktree, tracked[0].name) {
		look.State = FileConsent
		return look
	}
	look.State = stateOfFile(worktree, rel, expected, look.Tracked)
	return look
}

func stateOfFile(worktree, rel string, expected ExpectedFile, tracked bool) FileState {
	current, err := readProviderFile(worktree, rel)
	if _, foreign := errors.AsType[*ForeignFileError](err); foreign && tracked {
		return FileCurrent
	}
	if err != nil {
		return FileFailed
	}
	if bytes.Equal(current, expected.Content) || current == nil && expected.Optional {
		return FileCurrent
	}
	return FileStale
}

func readProviderFile(worktree, rel string) ([]byte, error) {
	var content []byte
	err := withExistingHome(worktree, func(home homeFS) error {
		recorded, err := readFootprints(home)
		if err != nil {
			return err
		}
		err = checkFootprint(home, rel, recorded, nil)
		if err != nil {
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
