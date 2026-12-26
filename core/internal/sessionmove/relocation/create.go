package relocation

import "context"

// CreateAt makes the worktree of a session on its destination, and refuses one that is not at want. create answers an empty
// path when the project there is not a git repository.
func CreateAt(ctx context.Context, want string, create func(ctx context.Context) (string, error)) error {
	path, err := create(ctx)
	if err != nil {
		return err
	}
	if path == "" {
		return ErrNotGit
	}
	if path != want {
		return &OtherPathError{Path: path, Want: want}
	}
	return nil
}
