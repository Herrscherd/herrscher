package skillrepo

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
)

const guardSecret = "xo" + "xb-1234567890abcdefghij"

func assertNoFileHolds(t *testing.T, root, secret string) {
	t.Helper()
	err := filepath.WalkDir(root, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if entry.IsDir() {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if bytes.Contains(data, []byte(secret)) {
			t.Errorf("%s holds the secret", path)
		}
		return nil
	})
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		t.Fatal(err)
	}
}

func openedProposalsOf(t *testing.T, lib *skilllibrary.Library, name string) int {
	t.Helper()
	proposals, err := lib.Proposals(name)
	if err != nil {
		t.Fatal(err)
	}
	open := 0
	for index := range proposals {
		if proposals[index].Status == skilllibrary.StatusOpen {
			open++
		}
	}
	return open
}

func TestFollowRefusesASecretInTheAddressBeforeWritingAnything(t *testing.T) {
	libDir := t.TempDir()
	lib := skilllibrary.Open(libDir, fixedClock)
	workDir := filepath.Join(t.TempDir(), "skill-repos")
	service := NewService(lib, workDir, DefaultLimits(), fixedClock)
	origin := "https://personne:" + guardSecret + "@example.invalid/depot.git"

	_, err := service.Follow(context.Background(), newFollowOf(t, origin), testOptions(t, true))
	if err == nil {
		t.Fatal("an address with a password was followed")
	}
	if !errors.Is(err, ErrOriginRefused) {
		t.Fatalf("the address was refused for another reason: %v", err)
	}
	if strings.Contains(err.Error(), guardSecret) {
		t.Fatalf("the refusal shows the secret: %v", err)
	}
	if follows, err := lib.Follows(); err != nil || len(follows) != 0 {
		t.Fatalf("follows = %v, %v: a refused address was recorded", follows, err)
	}
	assertNoFileHolds(t, libDir, guardSecret)
	assertNoFileHolds(t, workDir, guardSecret)
}

func TestFollowRecordsNothingWhenTheRepositoryCannotBeRead(t *testing.T) {
	service, lib, _ := newService(t, DefaultLimits())
	origin := filepath.Join(t.TempDir(), "absent")

	if _, err := service.Follow(context.Background(), newFollowOf(t, origin), testOptions(t, true)); err == nil {
		t.Fatal("a repository that does not exist was followed")
	}
	if follows, err := lib.Follows(); err != nil || len(follows) != 0 {
		t.Fatalf("follows = %v, %v: an unreadable repository was recorded", follows, err)
	}
	_, err := service.Follow(context.Background(), newFollowOf(t, origin), testOptions(t, true))
	if errors.Is(err, skilllibrary.ErrDuplicateFollow) {
		t.Fatal("the second attempt says the repository is already followed")
	}
}

func TestCheckAllMarksTheRepositoriesItDidNotReachAsNotRechecked(t *testing.T) {
	limits := DefaultLimits()
	limits.CloneTimeout = time.Nanosecond
	service, lib, _ := newService(t, limits)
	testFollow(t, lib, filepath.Join(t.TempDir(), "one"))
	testFollow(t, lib, filepath.Join(t.TempDir(), "two"))

	outcomes, err := service.CheckAll(context.Background(), testOptions(t, false))
	if err != nil || len(outcomes) != 2 {
		t.Fatalf("CheckAll = %d outcomes, %v", len(outcomes), err)
	}
	if !errors.Is(outcomes[1].Err, ErrNotRechecked) {
		t.Fatalf("second outcome = %v, want ErrNotRechecked", outcomes[1].Err)
	}
	if FaultOf(ErrNotRechecked) != FaultSkipped {
		t.Fatalf("fault of a skipped check = %v, want %v", FaultOf(ErrNotRechecked), FaultSkipped)
	}
}

func TestLimitsBoundsCoverTheirVerbs(t *testing.T) {
	limits := Limits{CloneTimeout: time.Minute, LockWait: 10 * time.Minute}
	if got, want := limits.OneBound(), limits.LockWait+limits.CloneTimeout+boundMargin; got != want {
		t.Fatalf("OneBound = %v, want %v", got, want)
	}
	if got, want := limits.AllBound(), limits.LockWait+time.Duration(skilllibrary.MaxFollows+1)*limits.CloneTimeout+boundMargin; got != want {
		t.Fatalf("AllBound = %v, want %v", got, want)
	}
}

func sshCommandSeenBy(t *testing.T, env []string) string {
	t.Helper()
	cmd := exec.Command("sh", "-c", `printf %s "$GIT_SSH_COMMAND"`)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Env = env
	if err := runGit(t.Context(), cmd); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestGitRunsWithANonInteractiveSSHCommand(t *testing.T) {
	seen := sshCommandSeenBy(t, []string{"PATH=" + os.Getenv("PATH")})
	if seen != gitenv.SSHCommand || !strings.Contains(seen, "BatchMode=yes") {
		t.Fatalf("GIT_SSH_COMMAND = %q, want the non-interactive command", seen)
	}
}

func TestGitKeepsTheOperatorsSSHCommand(t *testing.T) {
	const operator = "ssh -i /keys/deploy"
	seen := sshCommandSeenBy(t, []string{"PATH=" + os.Getenv("PATH"), "GIT_SSH_COMMAND=" + operator})
	if seen != operator {
		t.Fatalf("GIT_SSH_COMMAND = %q, want the operator's %q", seen, operator)
	}
}

func TestSyncDoesNotProposeOnASkillAPersonCreatedAgain(t *testing.T) {
	repo := newUpstream(t)
	lib := skilllibrary.Open(t.TempDir(), time.Now)
	follow := testFollow(t, lib, repo)
	if err := follow.Remember("notes", "sha256:handled-before"); err != nil {
		t.Fatal(err)
	}
	if err := lib.SaveFollow(context.Background(), follow); err != nil {
		t.Fatal(err)
	}
	mine := fstest.MapFS{"SKILL.md": &fstest.MapFile{Data: []byte(skillBody("mine"))}}
	if _, _, err := lib.Create(context.Background(), skilllibrary.Spec{Name: "notes", Owner: testOwner(t), Source: skilllibrary.SourceCreated}, testAuthor(t), mine, "", allowAll); err != nil {
		t.Fatal(err)
	}
	writeUpstream(t, repo, "notes", skillBody("a person wrote this"))
	commitUpstream(t, repo, "edit notes")
	checkout, commit := checkoutOf(t, repo)

	_, report, err := Sync(context.Background(), lib, follow, checkout, commit, testOptions(t, true))
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Collisions) != 1 || len(report.Proposed) != 0 {
		t.Fatalf("report = %+v, want a collision and no proposal", report)
	}
	if n := openedProposalsOf(t, lib, "notes"); n != 0 {
		t.Fatalf("open proposals = %d on a skill the repository does not own", n)
	}
}

func TestSyncWithdrawsAProposalTheUpstreamTookBack(t *testing.T) {
	repo := newUpstream(t)
	lib := skilllibrary.Open(t.TempDir(), time.Now)
	checkout, commit := checkoutOf(t, repo)
	follow, _, err := Sync(context.Background(), lib, testFollow(t, lib, repo), checkout, commit, testOptions(t, true))
	if err != nil {
		t.Fatal(err)
	}

	writeUpstream(t, repo, "notes", skillBody("write things down, twice"))
	commitUpstream(t, repo, "edit notes")
	checkout, commit = checkoutOf(t, repo)
	follow, _, err = Sync(context.Background(), lib, follow, checkout, commit, testOptions(t, true))
	if err != nil {
		t.Fatal(err)
	}
	if n := openedProposalsOf(t, lib, "notes"); n != 1 {
		t.Fatalf("open proposals after the edit = %d, want 1", n)
	}

	writeUpstream(t, repo, "notes", skillBody("write things down"))
	commitUpstream(t, repo, "revert notes")
	checkout, commit = checkoutOf(t, repo)
	_, report, err := Sync(context.Background(), lib, follow, checkout, commit, testOptions(t, true))
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Unchanged) != 1 {
		t.Fatalf("report = %+v, want the reverted skill unchanged", report)
	}
	if n := openedProposalsOf(t, lib, "notes"); n != 0 {
		t.Fatalf("open proposals after the revert = %d, want 0", n)
	}
}

func TestSyncReplacesTheOpenProposalAcrossAFollowAgain(t *testing.T) {
	repo := newUpstream(t)
	lib := skilllibrary.Open(t.TempDir(), time.Now)
	checkout, commit := checkoutOf(t, repo)
	first, _, err := Sync(context.Background(), lib, testFollow(t, lib, repo), checkout, commit, testOptions(t, true))
	if err != nil {
		t.Fatal(err)
	}

	writeUpstream(t, repo, "notes", skillBody("write things down, twice"))
	commitUpstream(t, repo, "edit notes")
	checkout, commit = checkoutOf(t, repo)
	if _, _, err := Sync(context.Background(), lib, first, checkout, commit, testOptions(t, true)); err != nil {
		t.Fatal(err)
	}
	if err := lib.RemoveFollow(context.Background(), first.ID); err != nil {
		t.Fatal(err)
	}

	again := testFollow(t, lib, repo)
	if _, _, err := Sync(context.Background(), lib, again, checkout, commit, testOptions(t, true)); err != nil {
		t.Fatal(err)
	}
	if n := openedProposalsOf(t, lib, "notes"); n != 1 {
		t.Fatalf("open proposals after following again = %d, want the one open proposal replaced", n)
	}
}

func TestSyncIgnoresHiddenFoldersAsSkills(t *testing.T) {
	repo := newUpstream(t)
	writeUpstream(t, repo, ".hidden", skillBody("never a skill"))
	commitUpstream(t, repo, "add a hidden folder")
	checkout, commit := checkoutOf(t, repo)
	lib := skilllibrary.Open(t.TempDir(), time.Now)

	_, report, err := Sync(context.Background(), lib, testFollow(t, lib, repo), checkout, commit, testOptions(t, true))
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Created) != 1 || report.Created[0] != "notes" {
		t.Fatalf("created = %v, want only notes", report.Created)
	}
}

func TestFollowRefusesAFolderOutsideTheRepositoryBeforeWritingAnything(t *testing.T) {
	libDir := t.TempDir()
	lib := skilllibrary.Open(libDir, fixedClock)
	workDir := filepath.Join(t.TempDir(), "skill-repos")
	service := NewService(lib, workDir, DefaultLimits(), fixedClock)
	follow := newFollowOf(t, "https://example.invalid/depot.git")
	follow.Path = "../outside"

	_, err := service.Follow(context.Background(), follow, testOptions(t, true))
	if !errors.Is(err, ErrPathRefused) {
		t.Fatalf("a folder outside the repository was not refused as a path: %v", err)
	}
	if follows, err := lib.Follows(); err != nil || len(follows) != 0 {
		t.Fatalf("follows = %v, %v: a refused branch was recorded", follows, err)
	}
}

func TestCheckAllKeepsTheReasonOfAFollowThatFailsAndChecksTheOthers(t *testing.T) {
	vanished := newUpstream(t)
	kept := newUpstream(t)
	service, lib, _ := newService(t, DefaultLimits())
	first, err := service.Follow(context.Background(), newFollowOf(t, vanished), testOptions(t, true))
	if err != nil || first.Err != nil {
		t.Fatalf("Follow = %v, outcome %v", err, first.Err)
	}
	if _, err := service.Follow(context.Background(), newFollowOf(t, kept), testOptions(t, true)); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(vanished); err != nil {
		t.Fatal(err)
	}
	outcomes, err := service.CheckAll(context.Background(), testOptions(t, true))
	if err != nil {
		t.Fatal(err)
	}
	if len(outcomes) != 2 {
		t.Fatalf("outcomes = %d, want both follows checked", len(outcomes))
	}
	failed := outcomes[0]
	if failed.Follow.ID != first.Follow.ID || !errors.Is(failed.Err, ErrCheckout) {
		t.Fatalf("the vanished follow outcome = %+v, want ErrCheckout on it", failed)
	}
	if outcomes[1].Err != nil {
		t.Fatalf("the other follow failed: %v", outcomes[1].Err)
	}
	stored, err := lib.Follow(first.Follow.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored.Error != string(FaultCheckout) {
		t.Fatalf("stored reason = %q, want %q", stored.Error, FaultCheckout)
	}
}
