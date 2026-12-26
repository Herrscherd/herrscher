package worktree

import (
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestOriginStartFetchesTheDefaultBranchAndStartsFromOrigin(t *testing.T) {
	shop := newRetireShop(t)

	base, err := OriginStart(t.Context(), shop.repo)
	if err != nil {
		t.Fatal(err)
	}
	if base != "origin/main" {
		t.Fatalf("base = %q, want origin/main", base)
	}
}

func TestOriginStartKeepsTheLastKnownBaseWhenTheFetchFails(t *testing.T) {
	shop := newRetireShop(t)
	gitenvtest.Git(t, shop.repo, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone.git"))

	base, err := OriginStart(t.Context(), shop.repo)
	if err == nil {
		t.Fatal("a failed fetch was not reported")
	}
	if base != "origin/main" {
		t.Fatalf("base = %q, want the last known origin/main", base)
	}
}
