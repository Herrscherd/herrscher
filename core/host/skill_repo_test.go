package host

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
)

func skillImportHome(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
}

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

func TestRepoVerbsNeedTheOperatorRoleForAMember(t *testing.T) {
	skillImportHome(t)
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	repo := skillRepoUpstream(t)
	skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "repo", "follow", repo, "--yes")
	lib := skilllibrary.Open(skillLibraryRoot(statePathOf(st)), nil)
	follows, err := lib.Follows()
	if err != nil || len(follows) != 1 {
		t.Fatalf("follows = %v, %v", follows, err)
	}
	id := strconv.Itoa(follows[0].ID)

	for _, args := range [][]string{
		{"skill", "repo", "follow", repo, "--yes"},
		{"skill", "repo", "unfollow", id},
		{"skill", "repo", "check"},
	} {
		_, err := skillTestRun(t, h, skillTestBob, args...)
		refused, typed := errors.AsType[*accessDeniedError](err)
		if !typed || refused.Refusal.Kind != authz.RefusalNeedsRole {
			t.Fatalf("%v as a member = %v, want a needs-role refusal", args, err)
		}
	}
	if follows, err := lib.Follows(); err != nil || len(follows) != 1 {
		t.Fatalf("a refused unfollow changed the follows: %v %v", follows, err)
	}
}

func TestRepoListDoesNotShowTheOriginToAMember(t *testing.T) {
	skillImportHome(t)
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	repo := skillRepoUpstream(t)
	skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "repo", "follow", repo, "--yes")

	text, err := skillTestRun(t, h, skillTestAlice, "skill", "repo", "list")
	if err == nil && strings.Contains(text, repo) {
		t.Fatalf("a member saw the origin of a followed repository: %q", text)
	}
	if err != nil && strings.Contains(err.Error(), repo) {
		t.Fatalf("the refusal shows the origin: %v", err)
	}
}

func TestRepoFollowWarnsAboutAPossibleSecretWithoutShowingIt(t *testing.T) {
	skillImportHome(t)
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	repo := skillRepoUpstream(t)
	if err := os.WriteFile(filepath.Join(repo, "notes", "setup.sh"), []byte("DB_PASSWORD=$(printf S3cr3tPassw0rdValue1)\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	gitenvtest.Git(t, repo, "add", "-A")
	gitenvtest.Git(t, repo, "commit", "-q", "-m", "add setup")

	text := skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "repo", "follow", repo, "--yes")
	if !strings.Contains(text, "warning on notes: setup.sh:1") {
		t.Fatalf("the warning is missing: %q", text)
	}
	if strings.Contains(text, "S3cr3tPassw0rdValue1") {
		t.Fatalf("the warning shows the value: %q", text)
	}
}
