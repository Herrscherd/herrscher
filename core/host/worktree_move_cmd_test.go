package host

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestWorktreeMoveRefusesAPathThisInstanceDidNotRecord(t *testing.T) {
	instance := "alice"
	args := []string{"move", "--op", "capture", "--repo", t.TempDir(), "--instance", instance, "--worktree", t.TempDir()}
	if err := RunWorktree(t.Context(), clitext.NewMessages(), args); !errors.Is(err, errMoveForeignPath) {
		t.Fatalf("err = %v, want errMoveForeignPath", err)
	}
}

func TestWorktreeMoveNeedsItsRepositoryAndWorktree(t *testing.T) {
	args := []string{"move", "--op", "capture", "--instance", "alice"}
	var flagsErr *worktreeFlagsError
	if err := RunWorktree(t.Context(), clitext.NewMessages(), args); !errors.As(err, &flagsErr) {
		t.Fatalf("err = %v, want a worktreeFlagsError", err)
	}
}

func TestWorktreeMoveRefusesAManifestThatIsNotJSON(t *testing.T) {
	if _, err := decodeMoveManifest("{not json"); !errors.Is(err, errMoveManifest) {
		t.Fatalf("err = %v, want errMoveManifest", err)
	}
}
