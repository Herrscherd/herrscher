package host

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/state/skilllibrary"
)

func skillRepoUpstream(t *testing.T) string {
	t.Helper()
	repo := gitenvtest.NewRepo(t, "main")
	dir := filepath.Join(repo, "notes")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(skillTestBody("notes", "write things down")), 0o600); err != nil {
		t.Fatal(err)
	}
	gitenvtest.Git(t, repo, "add", "-A")
	gitenvtest.Git(t, repo, "commit", "-q", "-m", "add notes")
	return repo
}

func TestRepoFollowDryRunWritesNothingAndYesCreatesTheFollowedSkill(t *testing.T) {
	skillImportHome(t)
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	repo := skillRepoUpstream(t)
	lib := skilllibrary.Open(skillLibraryRoot(statePathOf(st)), nil)

	skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "repo", "follow", repo)
	if _, err := lib.Get("notes"); err == nil {
		t.Fatal("dry run wrote the skill")
	}
	if follows, err := lib.Follows(); err != nil || len(follows) != 0 {
		t.Fatalf("dry run recorded a follow: %v %v", follows, err)
	}

	skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "repo", "follow", repo, "--yes")
	if _, err := lib.Get("notes"); err != nil {
		t.Fatalf("follow --yes did not create the skill: %v", err)
	}
	if list := skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "repo", "list"); !strings.Contains(list, repo) {
		t.Fatalf("list does not show the followed repository: %q", list)
	}
}

func TestRepoFollowRefusesANonLocalActor(t *testing.T) {
	skillImportHome(t)
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	repo := skillRepoUpstream(t)

	if _, err := skillTestRun(t, h, skillTestAlice, "skill", "repo", "follow", repo, "--yes"); err == nil {
		t.Fatal("a non-local member followed a repository")
	}
	lib := skilllibrary.Open(skillLibraryRoot(statePathOf(st)), nil)
	if follows, err := lib.Follows(); err != nil || len(follows) != 0 {
		t.Fatalf("a refused follow was recorded: %v %v", follows, err)
	}
}
