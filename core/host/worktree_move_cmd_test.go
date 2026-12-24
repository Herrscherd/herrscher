package host

import (
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/instanceid"
)

func TestWorktreeMoveRefusesAPathThisInstanceDidNotRecord(t *testing.T) {
	instance := instanceid.Generate()
	args := []string{"move", "--op", "capture", "--repo", t.TempDir(), "--instance", instance, "--worktree", t.TempDir()}
	if err := RunWorktree(t.Context(), clitext.NewMessages(), clitext.NewMessages(), args); !errors.Is(err, errMoveForeignPath) {
		t.Fatalf("err = %v, want errMoveForeignPath", err)
	}
}

func TestWorktreeMoveNeedsItsRepositoryAndWorktree(t *testing.T) {
	args := []string{"move", "--op", "capture", "--instance", instanceid.Generate()}
	var flagsErr *worktreeFlagsError
	if err := RunWorktree(t.Context(), clitext.NewMessages(), clitext.NewMessages(), args); !errors.As(err, &flagsErr) {
		t.Fatalf("err = %v, want a worktreeFlagsError", err)
	}
}

func TestWorktreeMoveRefusesAManifestThatIsNotJSON(t *testing.T) {
	if _, err := decodeMoveManifest("{not json"); !errors.Is(err, errMoveManifest) {
		t.Fatalf("err = %v, want errMoveManifest", err)
	}
}
