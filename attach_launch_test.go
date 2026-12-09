package main

import (
	"context"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/Herrscherd/herrscher/core/attach"
	"github.com/Herrscherd/herrscher/core/gitenv"
)

type stubFrontend struct {
	run func(ctx context.Context, req attach.Request) error
}

func (s stubFrontend) Attach(ctx context.Context, req attach.Request) error {
	return s.run(ctx, req)
}

func tempStatePath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "state.json")
}

func TestAttachedLaunchPlacesTheSessionInTheRepositoryOfTheServedState(t *testing.T) {
	workspace := t.TempDir()
	repo := filepath.Join(workspace, "herrscher")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	if out, err := gitenv.Command(context.Background(), "init", "-q", repo).CombinedOutput(); err != nil {
		t.Fatalf("git init: %v: %s", err, out)
	}
	statePath := tempStatePath(t)
	if err := os.WriteFile(statePath, []byte(`{"format":1,"workspace":`+strconv.Quote(workspace)+`}`), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("STATE_DIR", t.TempDir())
	t.Chdir(repo)

	argv := attachedLaunch(context.Background(), statePath, "work")
	if !containsPair(argv, "--project", "herrscher") {
		t.Fatalf("attachedLaunch = %v, want --project herrscher from the attached state", argv)
	}
}

func containsPair(argv []string, flag, value string) bool {
	for idx := 0; idx+1 < len(argv); idx++ {
		if argv[idx] == flag && argv[idx+1] == value {
			return true
		}
	}
	return false
}
