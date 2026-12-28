package host

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/access/admission"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/skillview"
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
	lib := skilllibrary.Open(skillview.LibraryRoot(st.Path()), nil)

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

func skillTestRunAs(t *testing.T, h *hub, principal authz.Principal, args ...string) (string, error) {
	t.Helper()
	return skillTestRunCtx(authz.WithPrincipal(t.Context(), principal), t, h, args...)
}

func TestRepoVerbsNeedTheOperatorRoleForAMember(t *testing.T) {
	skillImportHome(t)
	st := authzState(t, []state.Session{{Name: "revue"}, {Name: "lead"}}, map[string]string{skillTestBob: "member", authz.SessionPrefix + "lead": "steward"})
	h := skillTestHub(t, st)
	repo := skillRepoUpstream(t)
	skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "repo", "follow", repo, "--yes")
	lib := skilllibrary.Open(skillview.LibraryRoot(st.Path()), nil)
	follows, err := lib.Follows()
	if err != nil || len(follows) != 1 {
		t.Fatalf("follows = %v, %v", follows, err)
	}
	id := strconv.Itoa(follows[0].ID)
	if list := skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "repo", "list"); !strings.Contains(list, repo) {
		t.Fatalf("the operator does not see the origin: %q", list)
	}

	for _, principal := range []authz.Principal{{ID: skillTestBob}, authz.SessionPrincipal("revue"), authz.SessionPrincipal("lead")} {
		for _, args := range [][]string{
			{"skill", "repo", "list"},
			{"skill", "repo", "follow", repo, "--yes"},
			{"skill", "repo", "unfollow", id},
			{"skill", "repo", "check"},
		} {
			text, err := skillTestRunAs(t, h, principal, args...)
			refused, typed := errors.AsType[*admission.DeniedError](err)
			if !typed || (refused.Refusal.Kind != authz.RefusalNeedsRole && refused.Refusal.Kind != authz.RefusalNeverForSession) {
				t.Fatalf("%v as %q = %q, %v, want a refusal for the role", args, principal.ID, text, err)
			}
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
	refused, typed := errors.AsType[*admission.DeniedError](err)
	if !typed || refused.Refusal.Kind != authz.RefusalNeedsRole {
		t.Fatalf("a member's list = %q, %v, want a needs-role refusal", text, err)
	}
	if strings.Contains(err.Error(), repo) || strings.Contains(text, repo) {
		t.Fatalf("the member saw the origin of a followed repository: %q %v", text, err)
	}
}

func TestRepoFollowRefusesASecretAddressAndRecordsNothing(t *testing.T) {
	skillImportHome(t)
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	secret := "xo" + "xb-1234567890abcdefghij"
	origin := "https://personne:" + secret + "@example.invalid/depot.git"

	text, err := skillTestRun(t, h, authz.LocalPrincipal, "skill", "repo", "follow", origin, "--yes")
	if err == nil {
		t.Fatalf("an address with a password was followed: %q", text)
	}
	if strings.Contains(err.Error(), secret) || strings.Contains(text, secret) {
		t.Fatalf("the refusal shows the secret: %v", err)
	}
	list := skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "repo", "list")
	if strings.Contains(list, secret) || strings.Contains(list, "example.invalid") {
		t.Fatalf("the list shows the refused address: %q", list)
	}
}

func TestRepoFollowOfAMissingRepositoryRecordsNothing(t *testing.T) {
	skillImportHome(t)
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	missing := filepath.Join(t.TempDir(), "absent")

	if _, err := skillTestRun(t, h, authz.LocalPrincipal, "skill", "repo", "follow", missing, "--yes"); err == nil {
		t.Fatal("a missing repository was followed")
	}
	lib := skilllibrary.Open(skillview.LibraryRoot(st.Path()), nil)
	if follows, err := lib.Follows(); err != nil || len(follows) != 0 {
		t.Fatalf("follows = %v, %v: a failed first pass left a follow behind", follows, err)
	}
	if _, err := skillTestRun(t, h, authz.LocalPrincipal, "skill", "repo", "follow", missing, "--yes"); errors.Is(err, skilllibrary.ErrDuplicateFollow) {
		t.Fatal("the second attempt says the repository is already followed")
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

func TestRepoFollowWithoutAnAddressSaysWhatIsMissing(t *testing.T) {
	skillImportHome(t)
	st := skillTestStore(t)
	h := skillTestHub(t, st)

	_, err := skillTestRun(t, h, authz.LocalPrincipal, "skill", "repo", "follow", "")
	if err == nil || !strings.Contains(err.Error(), "give the address of the repository to follow") {
		t.Fatalf("follow without an address = %v, want the missing address said", err)
	}
	if errors.Is(err, skilllibrary.ErrInvalidOwner) {
		t.Fatal("the missing address is reported as an invalid owner")
	}
}

func TestRepoRefusedSkillSaysWhyInItsOwnWords(t *testing.T) {
	skillImportHome(t)
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	repo := skillRepoUpstream(t)
	secret := "xo" + "xb-1234567890abcdefghij"
	if err := os.WriteFile(filepath.Join(repo, "notes", "SKILL.md"), []byte(skillTestBody("notes", "token "+secret)), 0o600); err != nil {
		t.Fatal(err)
	}
	gitenvtest.Git(t, repo, "add", "-A")
	gitenvtest.Git(t, repo, "commit", "-q", "-m", "leak")

	text := skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "repo", "follow", repo, "--yes")
	if strings.Contains(text, secret) {
		t.Fatalf("the refusal shows the secret: %q", text)
	}
	if !strings.Contains(text, "skill notes was refused by its checks") {
		t.Fatalf("the refusal does not say why in the catalogue's words: %q", text)
	}
}

func TestProposalFromAFollowedRepoSaysSoWithItsCommit(t *testing.T) {
	skillImportHome(t)
	st := skillTestStore(t)
	h := skillTestHub(t, st)
	repo := skillRepoUpstream(t)
	skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "repo", "follow", repo, "--yes")

	if err := os.WriteFile(filepath.Join(repo, "notes", "SKILL.md"), []byte(skillTestBody("notes", "write things down, twice")), 0o600); err != nil {
		t.Fatal(err)
	}
	gitenvtest.Git(t, repo, "add", "-A")
	gitenvtest.Git(t, repo, "commit", "-q", "-m", "edit notes")
	commit := strings.TrimSpace(gitenvtest.Git(t, repo, "rev-parse", "HEAD"))
	skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "repo", "check")

	listed := skillTestMustRun(t, h, authz.LocalPrincipal, "skill", "proposals")
	if !strings.Contains(listed, "from a followed repository, at commit "+commit) {
		t.Fatalf("the proposal list does not say where the proposal comes from: %q", listed)
	}
}
