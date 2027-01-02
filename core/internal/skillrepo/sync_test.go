package skillrepo

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/skills"
)

const leakedToken = "xo" + "xb-1234567890abcdefghij"

func namedBody(name, text string) string {
	return "---\nname: " + name + "\ndescription: a test skill\n---\n" + text
}

func repoSkillSpec(t *testing.T, name string) skilllibrary.Spec {
	t.Helper()
	return skilllibrary.Spec{Name: name, Owner: testOwner(t), Source: skilllibrary.SourceRepo}
}

func createHeld(t *testing.T, lib *skilllibrary.Library, checkout, name string) {
	t.Helper()
	if _, _, err := lib.Create(context.Background(), repoSkillSpec(t, name), testAuthor(t), os.DirFS(filepath.Join(checkout, name)), "", allowAll); err != nil {
		t.Fatal(err)
	}
}

func syncOnce(t *testing.T, lib *skilllibrary.Library, follow skilllibrary.Follow, repo string, opts Options) (skilllibrary.Follow, Report) {
	t.Helper()
	checkout, commit := checkoutOf(t, repo)
	next, report, err := Sync(context.Background(), lib, follow, checkout, commit, opts)
	if err != nil {
		t.Fatal(err)
	}
	return next, report
}

func TestSyncAdoptsARepoSkillAnInterruptedRunLeftBehind(t *testing.T) {
	repo := newUpstream(t)
	checkout, _ := checkoutOf(t, repo)
	lib := skilllibrary.Open(t.TempDir(), time.Now)
	createHeld(t, lib, checkout, "notes")

	follow, report := syncOnce(t, lib, testFollow(t, lib, repo), repo, testOptions(t, true))
	if len(report.Adopted) != 1 || report.Adopted[0] != "notes" || len(report.Created) != 0 {
		t.Fatalf("report = %+v, want notes adopted and not created", report)
	}
	saved, err := lib.Follow(follow.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := saved.Digested("notes"); !ok {
		t.Fatal("the adopted skill was not remembered by the follow")
	}
}

func TestSyncDryRunWritesNothingEvenForAnAdoption(t *testing.T) {
	repo := newUpstream(t)
	checkout, _ := checkoutOf(t, repo)
	lib := skilllibrary.Open(t.TempDir(), time.Now)
	createHeld(t, lib, checkout, "notes")
	writeUpstream(t, repo, "notes", skillBody("changed upstream after the crash"))
	commitUpstream(t, repo, "edit notes")
	follow := testFollow(t, lib, repo)

	_, report := syncOnce(t, lib, follow, repo, Options{Author: testAuthor(t), Create: true, DryRun: true, CreatePermit: allowAll, Permit: allowAll})
	if len(report.Adopted) != 1 {
		t.Fatalf("dry run report = %+v, want notes adopted", report)
	}
	saved, err := lib.Follow(follow.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(saved.Skills) != 0 {
		t.Fatalf("dry run remembered skills: %+v", saved.Skills)
	}
	proposals, err := lib.Proposals("notes")
	if err != nil || len(proposals) != 0 {
		t.Fatalf("dry run proposed changes: %+v, %v", proposals, err)
	}
}

func TestSyncReportsACollisionWhenAnotherFollowHoldsTheSkill(t *testing.T) {
	repo := newUpstream(t)
	lib := skilllibrary.Open(t.TempDir(), time.Now)
	first, report := syncOnce(t, lib, testFollow(t, lib, repo), repo, testOptions(t, true))
	if len(report.Created) != 1 {
		t.Fatalf("first follow report = %+v, want notes created", report)
	}

	other := testFollow(t, lib, "https://example.test/other.git")
	_, report = syncOnce(t, lib, other, repo, testOptions(t, true))
	if len(report.Collisions) != 1 || report.Collisions[0] != "notes" || len(report.Adopted) != 0 {
		t.Fatalf("second follow report = %+v, want notes reported as a collision", report)
	}
	if first.ID == other.ID {
		t.Fatal("the two follows share an identifier")
	}
}

func TestSyncSavesEachSkillTheFollowCreates(t *testing.T) {
	repo := newUpstream(t)
	writeUpstream(t, repo, "other", namedBody("other", "a second skill"))
	commitUpstream(t, repo, "add other")
	lib := skilllibrary.Open(t.TempDir(), time.Now)

	follow, _ := syncOnce(t, lib, testFollow(t, lib, repo), repo, testOptions(t, true))
	saved, err := lib.Follow(follow.ID)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"notes", "other"} {
		if _, ok := saved.Digested(name); !ok {
			t.Fatalf("the saved follow does not remember %s: %+v", name, saved.Skills)
		}
	}
}

func TestSyncRefusesToGrowPastTheSkillLimitAndWritesNothing(t *testing.T) {
	repo := newUpstream(t)
	checkout, commit := checkoutOf(t, repo)
	lib := skilllibrary.Open(t.TempDir(), time.Now)
	follow := testFollow(t, lib, repo)
	for index := range skilllibrary.MaxFollowedSkills {
		if err := follow.Remember(fmt.Sprintf("held-%03d", index), "digest"); err != nil {
			t.Fatal(err)
		}
	}

	_, _, err := Sync(context.Background(), lib, follow, checkout, commit, testOptions(t, true))
	if !errors.Is(err, skilllibrary.ErrTooManyFollowedSkills) {
		t.Fatalf("Sync = %v, want ErrTooManyFollowedSkills", err)
	}
	if _, err := lib.Get("notes"); !errors.Is(err, skilllibrary.ErrUnknownSkill) {
		t.Fatalf("a refused sync wrote the skill: %v", err)
	}
}

func TestSyncRefusesAnInnerSymlinkAndKeepsItsTargetOutOfTheLibrary(t *testing.T) {
	const private = "top-secret-target-text"
	repo := gitenvtest.NewRepo(t, "main")
	writeUpstream(t, repo, "notes", skillBody("write things down"))
	if err := os.WriteFile(filepath.Join(repo, "private.txt"), []byte(private), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../private.txt", filepath.Join(repo, "notes", "extra.txt")); err != nil {
		t.Fatal(err)
	}
	commitUpstream(t, repo, "add a link inside a skill")
	checkout, commit := checkoutOf(t, repo)
	libDir := t.TempDir()
	lib := skilllibrary.Open(libDir, time.Now)

	_, report, err := Sync(context.Background(), lib, testFollow(t, lib, repo), checkout, commit, testOptions(t, true))
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Refused) != 1 || report.Refused[0].Name != "notes" || len(report.Created) != 0 {
		t.Fatalf("report = %+v, want notes refused", report)
	}
	if !errors.Is(report.Refused[0].Err, skilllibrary.ErrSymlink) {
		t.Fatalf("refusal = %v, want ErrSymlink", report.Refused[0].Err)
	}
	if strings.Contains(treeText(t, libDir), private) {
		t.Fatal("the content behind the link reached the library")
	}
}

func treeText(t *testing.T, dir string) string {
	t.Helper()
	var text strings.Builder
	err := filepath.WalkDir(dir, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil || entry.IsDir() {
			return walkErr
		}
		data, readErr := os.ReadFile(path)
		text.Write(data)
		return readErr
	})
	if err != nil {
		t.Fatal(err)
	}
	return text.String()
}

func TestSyncHoldsARefusedProposalWithoutProposingItAgain(t *testing.T) {
	repo := newUpstream(t)
	lib := skilllibrary.Open(t.TempDir(), time.Now)
	follow, _ := syncOnce(t, lib, testFollow(t, lib, repo), repo, testOptions(t, true))

	writeUpstream(t, repo, "notes", skillBody("write things down, twice"))
	commitUpstream(t, repo, "edit notes")
	follow, report := syncOnce(t, lib, follow, repo, testOptions(t, true))
	if len(report.Proposed) != 1 {
		t.Fatalf("report = %+v, want one proposal", report)
	}
	proposals, err := lib.Proposals("notes")
	if err != nil || len(proposals) != 1 {
		t.Fatalf("proposals = %+v, %v", proposals, err)
	}
	_, err = lib.Refuse(context.Background(), "notes", proposals[0].ID, testAuthor(t), "not wanted", allowAll)
	if err != nil {
		t.Fatal(err)
	}

	_, report = syncOnce(t, lib, follow, repo, testOptions(t, true))
	if len(report.Proposed) != 0 || len(report.Unchanged) != 1 {
		t.Fatalf("report after the refusal = %+v, want notes unchanged", report)
	}
	proposals, err = lib.Proposals("notes")
	if err != nil || len(proposals) != 1 {
		t.Fatalf("proposals after the refusal = %+v, %v", proposals, err)
	}
}

func TestSyncReportsASkillThatLeftTheUpstreamAsMissing(t *testing.T) {
	repo := newUpstream(t)
	writeUpstream(t, repo, "other", namedBody("other", "a second skill"))
	commitUpstream(t, repo, "add other")
	lib := skilllibrary.Open(t.TempDir(), time.Now)
	follow, _ := syncOnce(t, lib, testFollow(t, lib, repo), repo, testOptions(t, true))

	if err := os.RemoveAll(filepath.Join(repo, "other")); err != nil {
		t.Fatal(err)
	}
	commitUpstream(t, repo, "remove other")
	_, report := syncOnce(t, lib, follow, repo, testOptions(t, true))
	if len(report.Missing) != 1 || report.Missing[0] != "other" {
		t.Fatalf("report = %+v, want other missing", report)
	}
}

func TestSyncRefusesASecretSkillWithItsReasonAndKeepsTheRest(t *testing.T) {
	repo := newUpstream(t)
	writeUpstream(t, repo, "leaky", namedBody("leaky", "Use "+leakedToken+" here.\n"))
	commitUpstream(t, repo, "add leaky")
	lib := skilllibrary.Open(t.TempDir(), time.Now)

	_, report := syncOnce(t, lib, testFollow(t, lib, repo), repo, testOptions(t, true))
	if len(report.Refused) != 1 || report.Refused[0].Name != "leaky" {
		t.Fatalf("report = %+v, want leaky refused", report)
	}
	if report.Refused[0].Err == nil || strings.Contains(report.Refused[0].Err.Error(), leakedToken) {
		t.Fatalf("refusal = %v, want a reason that does not show the value", report.Refused[0].Err)
	}
	if len(report.Created) != 1 || report.Created[0] != "notes" {
		t.Fatalf("the other skill was not created: %+v", report)
	}
	if _, err := lib.Get("leaky"); !errors.Is(err, skilllibrary.ErrUnknownSkill) {
		t.Fatalf("the secret skill was written: %v", err)
	}
}

func TestSyncWarnsAboutAPossibleSecretWithoutRefusingIt(t *testing.T) {
	repo := newUpstream(t)
	if err := os.WriteFile(filepath.Join(repo, "notes", "setup.sh"), []byte("DB_PASSWORD=$(printf S3cr3tPassw0rdValue1)\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	commitUpstream(t, repo, "add setup")
	lib := skilllibrary.Open(t.TempDir(), time.Now)

	_, report := syncOnce(t, lib, testFollow(t, lib, repo), repo, testOptions(t, true))
	if len(report.Created) != 1 || len(report.Refused) != 0 {
		t.Fatalf("report = %+v, want notes created", report)
	}
	if len(report.Warnings) != 1 || report.Warnings[0].Name != "notes" || len(report.Warnings[0].Findings) == 0 {
		t.Fatalf("warnings = %+v, want one possible secret on notes", report.Warnings)
	}
	if report.Warnings[0].Findings[0].Kind != skills.PossibleSecret {
		t.Fatalf("warning kind = %v, want possible secret", report.Warnings[0].Findings[0].Kind)
	}
	if strings.Contains(fmt.Sprint(report.Warnings), "S3cr3tPassw0rdValue1") {
		t.Fatal("the warning shows the value")
	}
}

func TestSyncAcceptedProposalBecomesANewVersionFromTheRepository(t *testing.T) {
	repo := newUpstream(t)
	lib := skilllibrary.Open(t.TempDir(), time.Now)
	follow, _ := syncOnce(t, lib, testFollow(t, lib, repo), repo, testOptions(t, true))
	before, err := lib.Get("notes")
	if err != nil {
		t.Fatal(err)
	}

	writeUpstream(t, repo, "notes", skillBody("accepted wording"))
	commitUpstream(t, repo, "edit notes")
	_, report := syncOnce(t, lib, follow, repo, testOptions(t, true))
	if len(report.Proposed) != 1 {
		t.Fatalf("report = %+v, want one proposal", report)
	}
	proposals, err := lib.Proposals("notes")
	if err != nil || len(proposals) != 1 {
		t.Fatalf("proposals = %+v, %v", proposals, err)
	}
	accepted, _, err := lib.Accept(context.Background(), "notes", proposals[0].ID, before.Current().Number, testAuthor(t), allowAll)
	if err != nil {
		t.Fatal(err)
	}
	if accepted.Current().Number != before.Current().Number+1 {
		t.Fatalf("version = %d, want %d", accepted.Current().Number, before.Current().Number+1)
	}
}

func TestSyncFollowsARewrittenUpstreamHistory(t *testing.T) {
	repo := newUpstream(t)
	lib := skilllibrary.Open(t.TempDir(), time.Now)
	follow, first := syncOnce(t, lib, testFollow(t, lib, repo), repo, testOptions(t, true))

	writeUpstream(t, repo, "notes", skillBody("rewritten wording"))
	gitenvtest.Git(t, repo, "add", "-A")
	gitenvtest.Git(t, repo, "commit", "-q", "--amend", "-m", "rewritten notes")
	_, report := syncOnce(t, lib, follow, repo, testOptions(t, true))
	if report.Commit == first.Commit || len(report.Proposed) != 1 {
		t.Fatalf("report = %+v after the rewrite of %s, want one proposal at the new commit", report, first.Commit)
	}
}

func TestSyncKeepsOtherSkillsWhenOneSkillHasTooManyOpenProposals(t *testing.T) {
	repo := newUpstream(t)
	writeUpstream(t, repo, "other", namedBody("other", "a second skill"))
	commitUpstream(t, repo, "add other")
	lib := skilllibrary.Open(t.TempDir(), time.Now)
	follow, _ := syncOnce(t, lib, testFollow(t, lib, repo), repo, testOptions(t, true))

	for author := 1; author <= 4; author++ {
		name, err := skilllibrary.NewAuthor("reviewer" + strconv.Itoa(author))
		if err != nil {
			t.Fatal(err)
		}
		for note := range skilllibrary.MaxOpenPerAuthor {
			content := fstest.MapFS{"SKILL.md": &fstest.MapFile{Data: []byte(namedBody("notes", fmt.Sprintf("open %d %d", author, note)))}}
			if _, _, err := lib.Propose(context.Background(), "notes", name, skilllibrary.OriginPerson, skilllibrary.Sender{}, content, "", allowAll); err != nil {
				t.Fatal(err)
			}
		}
	}

	writeUpstream(t, repo, "notes", skillBody("changed wording"))
	writeUpstream(t, repo, "other", namedBody("other", "changed too"))
	commitUpstream(t, repo, "change both")
	_, report := syncOnce(t, lib, follow, repo, testOptions(t, true))
	if len(report.Refused) != 1 || report.Refused[0].Name != "notes" || !errors.Is(report.Refused[0].Err, skilllibrary.ErrTooManyProposals) {
		t.Fatalf("report = %+v, want notes refused for too many proposals", report)
	}
	if len(report.Proposed) != 1 || report.Proposed[0] != "other" {
		t.Fatalf("report = %+v, want other still proposed", report)
	}
}

func TestSyncNeverReadsASkillFileThatIsALink(t *testing.T) {
	const private = "outer-file-target-text"
	repo := gitenvtest.NewRepo(t, "main")
	if err := os.WriteFile(filepath.Join(repo, "private.txt"), []byte(private), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(repo, "notes"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../private.txt", filepath.Join(repo, "notes", "SKILL.md")); err != nil {
		t.Fatal(err)
	}
	commitUpstream(t, repo, "a skill file that is a link")
	checkout, commit := checkoutOf(t, repo)
	libDir := t.TempDir()
	lib := skilllibrary.Open(libDir, time.Now)

	_, report, err := Sync(context.Background(), lib, testFollow(t, lib, repo), checkout, commit, testOptions(t, true))
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Created) != 0 {
		t.Fatalf("report = %+v, a skill whose file is a link was created", report)
	}
	if strings.Contains(treeText(t, libDir), private) {
		t.Fatal("the content behind the skill file link reached the library")
	}
}
