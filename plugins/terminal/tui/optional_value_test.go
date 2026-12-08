package tui

import (
	"context"
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestOptionalValueFailsOnExitCodeOneWhenItIsNotAnExitError(t *testing.T) {
	failing := func(_ context.Context, _ string, _ []string, _ cliTool, _ ...string) (string, error) {
		return "", &commandError{tool: toolGit, verb: "config", detail: "boom", exitCode: gitExitMissing, cause: errors.New("boom")}
	}
	repo := newGitRepo(t.TempDir(), failing)
	if _, err := repo.optionalValue(t.Context(), "config", "--get", "user.name"); err == nil {
		t.Fatal("an exit code 1 that did not come from a process exit was taken for an absent value")
	}
}

func TestOptionalValueIsEmptyWhenGitExitsOne(t *testing.T) {
	repo := newGitRepo(gitenvtest.NewRepo(t, "main"), nil)
	value, err := repo.optionalValue(t.Context(), "config", "--get", "herrscher.absent.key")
	if err != nil {
		t.Fatalf("an absent key failed: %v", err)
	}
	if value != "" {
		t.Fatalf("absent key = %q, want empty", value)
	}
}
