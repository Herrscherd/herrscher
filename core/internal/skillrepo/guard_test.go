package skillrepo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/internal/sshpolicy"
	"github.com/Herrscherd/herrscher/internal/filelock"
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

func openedNotesProposals(t *testing.T, lib *skilllibrary.Library) int {
	t.Helper()
	proposals, err := lib.Proposals("notes")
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

func sshCommandSeenByGit(t *testing.T) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "sh", "-c", `printf %s "$GIT_SSH_COMMAND"`)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Env = os.Environ()
	if err := runGit(t.Context(), cmd); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestGitRunsWithANonInteractiveSSHCommand(t *testing.T) {
	gitenvtest.WithoutChosenSSH(t)
	seen := sshCommandSeenByGit(t)
	if seen != sshpolicy.GitCommand() {
		t.Fatalf("GIT_SSH_COMMAND = %q, want the non-interactive command", seen)
	}
}

func TestGitKeepsTheOperatorsSSHCommand(t *testing.T) {
	const operator = "ssh -i /keys/deploy"
	t.Setenv("GIT_SSH_COMMAND", operator)
	seen := sshCommandSeenByGit(t)
	if seen != operator {
		t.Fatalf("GIT_SSH_COMMAND = %q, want the operator's %q", seen, operator)
	}
}

func TestGitKeepsTheOperatorsGitSSH(t *testing.T) {
	gitenvtest.WithoutChosenSSH(t)
	t.Setenv("GIT_SSH", "/usr/bin/operator-ssh")
	if seen := sshCommandSeenByGit(t); seen != "" {
		t.Fatalf("GIT_SSH_COMMAND = %q, want it unset so that git runs the GIT_SSH of the operator", seen)
	}
}

func TestGitKeepsTheOperatorsGlobalCoreSSHCommand(t *testing.T) {
	gitenvtest.WithoutChosenSSH(t)
	gitenvtest.IsolateGlobalConfig(t, "[core]\n\tsshCommand = operator-ssh\n")
	if seen := sshCommandSeenByGit(t); seen != "" {
		t.Fatalf("GIT_SSH_COMMAND = %q, want it unset so that git runs the core.sshCommand of the operator", seen)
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
	if n := openedNotesProposals(t, lib); n != 0 {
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
	if n := openedNotesProposals(t, lib); n != 1 {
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
	if n := openedNotesProposals(t, lib); n != 0 {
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
	if n := openedNotesProposals(t, lib); n != 1 {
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
	if _, err = service.Follow(context.Background(), newFollowOf(t, kept), testOptions(t, true)); err != nil {
		t.Fatal(err)
	}
	if err = os.RemoveAll(vanished); err != nil {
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

func TestFollowRecordsNothingWhenTheRepositoryHasTooManySkills(t *testing.T) {
	repo := newUpstream(t)
	for index := range skilllibrary.MaxFollowedSkills {
		name := fmt.Sprintf("skill-%03d", index)
		writeUpstream(t, repo, name, namedBody(name, "many"))
	}
	commitUpstream(t, repo, "add many skills")
	service, lib, _ := newService(t, DefaultLimits())

	_, err := service.Follow(context.Background(), newFollowOf(t, repo), testOptions(t, true))
	if !errors.Is(err, skilllibrary.ErrTooManyFollowedSkills) {
		t.Fatalf("Follow = %v, want ErrTooManyFollowedSkills", err)
	}
	follows, err := lib.Follows()
	if err != nil || len(follows) != 0 {
		t.Fatalf("follows = %+v, %v, want none recorded", follows, err)
	}
}

func TestFailKeepsTheReasonWhenItsDeadlineEndedAndTheLibraryIsBusy(t *testing.T) {
	repo := newUpstream(t)
	libDir := t.TempDir()
	lib := skilllibrary.Open(libDir, fixedClock)
	service := NewService(lib, filepath.Join(t.TempDir(), "skill-repos"), DefaultLimits(), fixedClock)
	first, err := service.Follow(context.Background(), newFollowOf(t, repo), testOptions(t, true))
	if err != nil || first.Err != nil {
		t.Fatalf("Follow = %v, outcome %v", err, first.Err)
	}

	root, err := os.OpenRoot(libDir)
	if err != nil {
		t.Fatal(err)
	}
	release, err := filelock.AcquireIn(context.Background(), root, libraryLockName)
	if err != nil {
		t.Fatal(err)
	}
	if err = root.Close(); err != nil {
		t.Fatal(err)
	}
	time.AfterFunc(200*time.Millisecond, release)

	ctx, cancel := context.WithTimeout(context.Background(), 0)
	defer cancel()
	service.fail(ctx, first.Follow, ErrCheckout)
	stored, err := lib.Follow(first.Follow.ID)
	if err != nil {
		t.Fatal(err)
	}
	if want := string(FaultCheckout); stored.Error != want {
		t.Fatalf("stored error = %q, want %q kept although the deadline ended", stored.Error, want)
	}
}

const libraryLockName = ".library.lock"

func TestWatchSizeCancelsOnceTheCheckoutGrowsPastItsLimit(t *testing.T) {
	dir := t.TempDir()
	limits := DefaultLimits()
	limits.MaxBytes = 16
	ctx, cancel := context.WithCancelCause(context.Background())
	defer cancel(nil)
	stop := watchSize(ctx, cancel, dir, limits)
	if err := os.WriteFile(filepath.Join(dir, "grown"), bytes.Repeat([]byte("x"), 64), 0o600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ctx.Done():
		if !errors.Is(context.Cause(ctx), ErrRepoTooLarge) {
			t.Fatalf("cause = %v, want ErrRepoTooLarge", context.Cause(ctx))
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the checkout grew past its limit and nothing cancelled the clone")
	}
	if err := stop(); !errors.Is(err, ErrRepoTooLarge) {
		t.Fatalf("stop = %v, want ErrRepoTooLarge once the checkout is too large", err)
	}
}

func refuseOpenNotes(t *testing.T, lib *skilllibrary.Library) {
	t.Helper()
	proposals, err := lib.Proposals("notes")
	if err != nil {
		t.Fatal(err)
	}
	for index := range proposals {
		if proposals[index].Status == skilllibrary.StatusOpen {
			if _, err := lib.Refuse(context.Background(), "notes", proposals[index].ID, testAuthor(t), "not wanted", allowAll); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func TestSyncDoesNotReproposeAVersionAfterItsProposalWasRefused(t *testing.T) {
	repo := newUpstream(t)
	lib := skilllibrary.Open(t.TempDir(), time.Now)
	follow, _ := syncOnce(t, lib, testFollow(t, lib, repo), repo, testOptions(t, true))
	writeUpstream(t, repo, "notes", skillBody("second wording"))
	commitUpstream(t, repo, "edit notes")
	follow, report := syncOnce(t, lib, follow, repo, testOptions(t, true))
	if len(report.Proposed) != 1 {
		t.Fatalf("report = %+v, want one proposal", report)
	}
	refuseOpenNotes(t, lib)

	_, report = syncOnce(t, lib, follow, repo, testOptions(t, true))
	if len(report.Proposed) != 0 || len(report.Unchanged) != 1 {
		t.Fatalf("report after the refusal and no upstream change = %+v, want notes unchanged", report)
	}
	if n := openedNotesProposals(t, lib); n != 0 {
		t.Fatalf("open proposals = %d, want none", n)
	}
}

func TestSyncDoesNotReproposeAnAcceptedVersionAfterALocalEdit(t *testing.T) {
	repo := newUpstream(t)
	lib := skilllibrary.Open(t.TempDir(), time.Now)
	follow, _ := syncOnce(t, lib, testFollow(t, lib, repo), repo, testOptions(t, true))
	writeUpstream(t, repo, "notes", skillBody("accepted wording"))
	commitUpstream(t, repo, "edit notes")
	follow, _ = syncOnce(t, lib, follow, repo, testOptions(t, true))
	proposals, err := lib.Proposals("notes")
	if err != nil || len(proposals) != 1 {
		t.Fatalf("proposals = %+v, %v", proposals, err)
	}
	before, err := lib.Get("notes")
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := lib.Accept(context.Background(), "notes", proposals[0].ID, before.Current().Number, testAuthor(t), allowAll); err != nil {
		t.Fatal(err)
	}
	edited := fstest.MapFS{"SKILL.md": {Data: []byte(skillBody("edited here"))}}
	if _, _, err := lib.AddVersion(context.Background(), "notes", before.Current().Number+1, testAuthor(t), edited, "local", allowAll); err != nil {
		t.Fatal(err)
	}

	_, report := syncOnce(t, lib, follow, repo, testOptions(t, true))
	if len(report.Proposed) != 0 {
		t.Fatalf("report = %+v, want the accepted version not proposed again", report)
	}
	if n := openedNotesProposals(t, lib); n != 0 {
		t.Fatalf("open proposals = %d, want none", n)
	}
}

func TestSyncProposesANewUpstreamVersionAfterARefusal(t *testing.T) {
	repo := newUpstream(t)
	lib := skilllibrary.Open(t.TempDir(), time.Now)
	follow, _ := syncOnce(t, lib, testFollow(t, lib, repo), repo, testOptions(t, true))
	writeUpstream(t, repo, "notes", skillBody("second wording"))
	commitUpstream(t, repo, "edit notes")
	follow, _ = syncOnce(t, lib, follow, repo, testOptions(t, true))
	refuseOpenNotes(t, lib)
	writeUpstream(t, repo, "notes", skillBody("third wording"))
	commitUpstream(t, repo, "edit notes again")

	_, report := syncOnce(t, lib, follow, repo, testOptions(t, true))
	if len(report.Proposed) != 1 {
		t.Fatalf("report = %+v, want the new version proposed", report)
	}
}

func TestSyncRefusesEverythingWhenTheOwnerIsGoneAndWritesNothing(t *testing.T) {
	repo := newUpstream(t)
	lib := skilllibrary.Open(t.TempDir(), time.Now)
	owner, err := skilllibrary.NewOwner(skilllibrary.OwnerOrg, "gone")
	if err != nil {
		t.Fatal(err)
	}
	follow, err := lib.AddFollow(context.Background(), skilllibrary.Follow{Origin: repo, Owner: owner, By: testAuthor(t)})
	if err != nil {
		t.Fatal(err)
	}
	follow, _ = syncOnce(t, lib, follow, repo, testOptions(t, true))
	writeUpstream(t, repo, "notes", skillBody("after the org was deleted"))
	writeUpstream(t, repo, "other", namedBody("other", "a new skill"))
	commitUpstream(t, repo, "edit and add")

	denied := Options{Author: testAuthor(t), Create: true, CreatePermit: denies, Permit: denies}
	_, report := syncOnce(t, lib, follow, repo, denied)
	if len(report.Proposed) != 0 || len(report.Created) != 0 {
		t.Fatalf("report = %+v, want nothing proposed or created", report)
	}
	if len(report.Refused) != 2 {
		t.Fatalf("refused = %+v, want notes and other refused", report.Refused)
	}
	for _, refusal := range report.Refused {
		if !errors.Is(refusal.Err, skilllibrary.ErrDenied) {
			t.Fatalf("refusal of %s = %v, want ErrDenied", refusal.Name, refusal.Err)
		}
	}
	if n := openedNotesProposals(t, lib); n != 0 {
		t.Fatalf("open proposals = %d, want none", n)
	}
	follows, err := lib.Follows()
	if err != nil || len(follows) != 1 || follows[0].Owner.ID() != "gone" {
		t.Fatalf("follows = %+v, %v, want the follow kept under its gone owner", follows, err)
	}
}

func denies(skilllibrary.Skill) error { return skilllibrary.ErrDenied }

func TestFetchStopsTheCloneWhenItsGitMetadataOutgrowsTheLimit(t *testing.T) {
	repo := newUpstream(t)
	for index := range 10000 {
		if err := os.WriteFile(filepath.Join(repo, fmt.Sprintf("f%05d", index)), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	commitUpstream(t, repo, "add many one-byte files")
	limits := DefaultLimits()
	limits.MaxBytes = 64 << 10
	limits.MaxFiles = 1 << 20
	_, err := Fetch(context.Background(), limits, repo, "", filepath.Join(t.TempDir(), "checkout"))
	if !errors.Is(err, ErrRepoTooLarge) {
		t.Fatalf("Fetch = %v, want ErrRepoTooLarge while the clone writes its git metadata", err)
	}
}

func fakeGit(t *testing.T, script string) {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake git is a shell script")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "git")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"+script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	if found, err := exec.LookPath("git"); err != nil || found != path {
		t.Fatalf("LookPath(git) = %q, %v, want the fake git %q", found, err, path)
	}
}

func TestFetchStopsTheGitProcessWhenTheCheckoutOutgrowsTheLimit(t *testing.T) {
	witness := filepath.Join(t.TempDir(), "witness")
	fakeGit(t, `if [ "$1" != clone ]; then exit 1; fi
for arg; do dir=$arg; done
mkdir -p "$dir"
head -c 200000 /dev/zero > "$dir/big"
sleep 3
: > "`+witness+`"
exit 0
`)
	limits := DefaultLimits()
	limits.MaxBytes = 64 << 10
	_, err := Fetch(context.Background(), limits, "https://example.test/r.git", "", filepath.Join(t.TempDir(), "checkout"))
	if !errors.Is(err, ErrRepoTooLarge) {
		t.Fatalf("Fetch = %v, want ErrRepoTooLarge", err)
	}
	if _, statErr := os.Stat(witness); statErr == nil {
		t.Fatal("the git process ran to its end after the checkout outgrew the limit")
	}
}

func TestFetchRefusesGitMetadataTooLargeEvenWhenGitExitsCleanly(t *testing.T) {
	fakeGit(t, `if [ "$1" != clone ]; then exit 1; fi
for arg; do dir=$arg; done
mkdir -p "$dir/.git"
head -c 200000 /dev/zero > "$dir/.git/big"
exit 0
`)
	limits := DefaultLimits()
	limits.MaxBytes = 64 << 10
	_, err := Fetch(context.Background(), limits, "https://example.test/r.git", "", filepath.Join(t.TempDir(), "checkout"))
	if !errors.Is(err, ErrRepoTooLarge) {
		t.Fatalf("Fetch = %v, want ErrRepoTooLarge rather than a checkout failure", err)
	}
}
