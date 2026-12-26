package worktree

import (
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestOriginStartFetchesTheDefaultBranchAndStartsFromOrigin(t *testing.T) {
	shop := newOriginWorkshop(t)

	base, err := OriginStart(t.Context(), shop.repo)
	if err != nil {
		t.Fatal(err)
	}
	if base != "origin/main" {
		t.Fatalf("base = %q, want origin/main", base)
	}
}

func TestOriginStartKeepsTheLastKnownBaseWhenTheFetchFails(t *testing.T) {
	shop := newOriginWorkshop(t)
	gitenvtest.Git(t, shop.repo, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone.git"))

	base, err := OriginStart(t.Context(), shop.repo)
	if err == nil {
		t.Fatal("a failed fetch was not reported")
	}
	if base != "origin/main" {
		t.Fatalf("base = %q, want the last known origin/main", base)
	}
}

func TestOriginStartReportsAnOriginWithoutADefaultBranch(t *testing.T) {
	shop := newOriginWorkshop(t)
	gitenvtest.Git(t, shop.repo, "remote", "set-head", "origin", "-d")

	base, err := OriginStart(t.Context(), shop.repo)
	if err == nil || base != "" {
		t.Fatalf("OriginStart = %q, %v, want an empty base and the missing default reported", base, err)
	}
}

func TestOriginStartIsSilentWithoutAnOriginRemote(t *testing.T) {
	shop := newProjectWorkshop(t)

	base, err := OriginStart(t.Context(), shop.repo)
	if err != nil || base != "" {
		t.Fatalf("OriginStart = %q, %v, want nothing and no error", base, err)
	}
}
