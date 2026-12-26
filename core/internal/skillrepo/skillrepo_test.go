package skillrepo

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"
	"time"

	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
)

func skillBody(text string) string {
	return "---\nname: notes\ndescription: a test skill\n---\n" + text
}

func writeUpstream(t *testing.T, repo, folder, body string) {
	t.Helper()
	dir := filepath.Join(repo, folder)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "SKILL.md"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func commitUpstream(t *testing.T, repo, message string) {
	t.Helper()
	gitenvtest.Git(t, repo, "add", "-A")
	gitenvtest.Git(t, repo, "commit", "-q", "-m", message)
}

func newUpstream(t *testing.T) string {
	t.Helper()
	repo := gitenvtest.NewRepo(t, "main")
	writeUpstream(t, repo, "notes", skillBody("write things down"))
	commitUpstream(t, repo, "add notes")
	return repo
}

func checkoutOf(t *testing.T, origin string) (string, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "checkout")
	commit, err := Fetch(context.Background(), DefaultLimits(), origin, "", dir)
	if err != nil {
		t.Fatal(err)
	}
	located, err := Locate(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	return located, commit
}

func allowAll(skilllibrary.Skill) error { return nil }

func testAuthor(t *testing.T) skilllibrary.Author {
	t.Helper()
	author, err := skilllibrary.NewAuthor("tester")
	if err != nil {
		t.Fatal(err)
	}
	return author
}

func testOwner(t *testing.T) skilllibrary.Owner {
	t.Helper()
	owner, err := skilllibrary.NewOwner(skilllibrary.OwnerPerson, "tester")
	if err != nil {
		t.Fatal(err)
	}
	return owner
}

func testOptions(t *testing.T, create bool) Options {
	t.Helper()
	return Options{Author: testAuthor(t), Create: create, CreatePermit: allowAll, Permit: allowAll}
}

func testFollow(t *testing.T, lib *skilllibrary.Library, origin string) skilllibrary.Follow {
	t.Helper()
	follow, err := lib.AddFollow(context.Background(), skilllibrary.Follow{Origin: origin, Owner: testOwner(t), By: testAuthor(t)})
	if err != nil {
		t.Fatal(err)
	}
	return follow
}

func TestCheckOriginRefusesAddressesThatCouldRunOrLeakCredentials(t *testing.T) {
	refused := []string{
		"",
		"-oProxyCommand=touch x",
		"https://user:secret@example.test/r.git",
		"https://example.test/r.git?token=abc",
		"ext::sh -c touch",
		"ext::sh",
		"fd::3",
		"https://example.test/a b.git",
		"ftp://example.test/r.git",
		"git:secret@example.test:r.git",
		"git@-example.test:r.git",
		"ssh://git@-example.test/r.git",
		"ssh://-oProxyCommand=touch@example.test/r.git",
		"@example.test:r.git",
		"ssh://@example.test/r.git",
		"ssh://%2Doption@example.test/r.git",
		"ssh://a%3Ab@example.test/r.git",
	}
	for _, origin := range refused {
		if err := CheckOrigin(origin); !errors.Is(err, ErrOriginRefused) {
			t.Errorf("CheckOrigin(%q) = %v, want ErrOriginRefused", origin, err)
		}
	}
	for _, origin := range []string{"https://example.test/r.git", "https://hote/x", "ssh://git@example.test/r.git", "ssh://git@hote/x", "git@example.test:groupe/r.git", "git@hote:groupe/depot", "example.test:groupe/r.git", "/srv/skills.git", "C:\\skills\\r.git", "C:/skills/r.git"} {
		if err := CheckOrigin(origin); err != nil {
			t.Errorf("CheckOrigin(%q) = %v, want nil", origin, err)
		}
	}
}

func TestCheckOriginAsksForAnAbsoluteLocalPath(t *testing.T) {
	for _, origin := range []string{"skills.git", "./skills.git", "../skills.git"} {
		if err := CheckOrigin(origin); !errors.Is(err, ErrLocalRelative) {
			t.Errorf("CheckOrigin(%q) = %v, want ErrLocalRelative", origin, err)
		}
	}
}

func TestCheckRefAndPathRefuseOptionsAndEscapes(t *testing.T) {
	if err := CheckRef("--upload-pack=touch x"); !errors.Is(err, ErrRefRefused) {
		t.Errorf("CheckRef option = %v, want ErrRefRefused", err)
	}
	for _, ref := range []string{"a..b", "main.lock", "feat/x/", "a b"} {
		if err := CheckRef(ref); !errors.Is(err, ErrRefRefused) {
			t.Errorf("CheckRef(%q) = %v, want ErrRefRefused", ref, err)
		}
	}
	if err := CheckRef("v1.0"); err != nil {
		t.Errorf("CheckRef(v1.0) = %v, want nil", err)
	}
	for _, folder := range []string{"../x", "/abs", "."} {
		if err := CheckPath(folder); !errors.Is(err, ErrPathRefused) {
			t.Errorf("CheckPath(%q) = %v, want ErrPathRefused", folder, err)
		}
	}
	if err := CheckPath("skills/shared"); err != nil {
		t.Errorf("CheckPath(skills/shared) = %v, want nil", err)
	}
}

func TestFetchRefusesAnUnknownBranchAsACheckoutFailure(t *testing.T) {
	repo := newUpstream(t)
	_, err := Fetch(context.Background(), DefaultLimits(), repo, "no-such-branch", filepath.Join(t.TempDir(), "checkout"))
	if !errors.Is(err, ErrCheckout) {
		t.Fatalf("Fetch unknown branch = %v, want ErrCheckout", err)
	}
}

func TestSyncAnnouncesNewSkillsWithoutWritingUnlessAsked(t *testing.T) {
	repo := newUpstream(t)
	checkout, commit := checkoutOf(t, repo)
	lib := skilllibrary.Open(t.TempDir(), time.Now)

	_, report, err := Sync(context.Background(), lib, testFollow(t, lib, repo), checkout, commit, testOptions(t, false))
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Announced) != 1 || report.Announced[0] != "notes" || len(report.Created) != 0 {
		t.Fatalf("dry run report = %+v, want notes announced only", report)
	}
	if _, err := lib.Get("notes"); !errors.Is(err, skilllibrary.ErrUnknownSkill) {
		t.Fatalf("dry run wrote the skill: %v", err)
	}
}

func TestSyncCreatesFollowedSkillsWhenAskedAndRemembersTheirDigest(t *testing.T) {
	repo := newUpstream(t)
	checkout, commit := checkoutOf(t, repo)
	lib := skilllibrary.Open(t.TempDir(), time.Now)

	follow, report, err := Sync(context.Background(), lib, testFollow(t, lib, repo), checkout, commit, testOptions(t, true))
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Created) != 1 || report.Created[0] != "notes" {
		t.Fatalf("report = %+v, want notes created", report)
	}
	skill, err := lib.Get("notes")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := follow.Digested("notes"); !ok || follow.Commit != commit {
		t.Fatalf("follow = %+v, want notes digested at commit %s", follow, commit)
	}
	if skill.Source() != skilllibrary.SourceRepo {
		t.Fatalf("source = %v, want repo", skill.Source())
	}
}

func TestSyncProposesUpstreamChangesWithoutMovingTheCurrentVersionAndNeverStacks(t *testing.T) {
	repo := newUpstream(t)
	checkout, commit := checkoutOf(t, repo)
	lib := skilllibrary.Open(t.TempDir(), time.Now)
	follow, _, err := Sync(context.Background(), lib, testFollow(t, lib, repo), checkout, commit, testOptions(t, true))
	if err != nil {
		t.Fatal(err)
	}
	before, err := lib.Get("notes")
	if err != nil {
		t.Fatal(err)
	}

	writeUpstream(t, repo, "notes", skillBody("write things down, twice"))
	commitUpstream(t, repo, "edit notes")
	checkout, commit = checkoutOf(t, repo)
	follow, report, err := Sync(context.Background(), lib, follow, checkout, commit, testOptions(t, true))
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Proposed) != 1 {
		t.Fatalf("report = %+v, want one proposal", report)
	}
	after, err := lib.Get("notes")
	if err != nil {
		t.Fatal(err)
	}
	if after.Current().Digest != before.Current().Digest {
		t.Fatal("an upstream change moved the current version")
	}

	writeUpstream(t, repo, "notes", skillBody("a third wording"))
	commitUpstream(t, repo, "edit notes again")
	checkout, commit = checkoutOf(t, repo)
	follow, _, err = Sync(context.Background(), lib, follow, checkout, commit, testOptions(t, true))
	if err != nil {
		t.Fatal(err)
	}
	proposals, err := lib.Proposals("notes")
	if err != nil {
		t.Fatal(err)
	}
	if len(proposals) != 1 {
		t.Fatalf("proposals = %d, want the second change to replace the first", len(proposals))
	}

	_, report, err = Sync(context.Background(), lib, follow, checkout, commit, testOptions(t, true))
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Unchanged) != 1 || len(report.Proposed) != 0 {
		t.Fatalf("same content report = %+v, want unchanged", report)
	}
}

func TestSyncReportsACollisionWithALocalSkillAndWritesNothing(t *testing.T) {
	repo := newUpstream(t)
	checkout, commit := checkoutOf(t, repo)
	lib := skilllibrary.Open(t.TempDir(), time.Now)
	local := fstest.MapFS{"SKILL.md": &fstest.MapFile{Data: []byte(skillBody("my own"))}}
	if _, _, err := lib.Create(context.Background(), skilllibrary.Spec{Name: "notes", Owner: testOwner(t), Source: skilllibrary.SourceCreated}, testAuthor(t), local, "", allowAll); err != nil {
		t.Fatal(err)
	}

	follow, report, err := Sync(context.Background(), lib, testFollow(t, lib, repo), checkout, commit, testOptions(t, true))
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Collisions) != 1 || report.Collisions[0] != "notes" || len(report.Created) != 0 {
		t.Fatalf("report = %+v, want notes reported as a collision", report)
	}
	if _, ok := follow.Digested("notes"); ok {
		t.Fatal("a collision was remembered as followed")
	}
	proposals, err := lib.Proposals("notes")
	if err != nil {
		t.Fatal(err)
	}
	if len(proposals) != 0 {
		t.Fatalf("a collision produced %d proposals", len(proposals))
	}
}

func TestSyncRefusesUpstreamLinksAndReportsTheirNames(t *testing.T) {
	repo := newUpstream(t)
	if err := os.Symlink(filepath.Join(repo, "notes"), filepath.Join(repo, "alias")); err != nil {
		t.Fatal(err)
	}
	commitUpstream(t, repo, "add alias")
	checkout, commit := checkoutOf(t, repo)
	lib := skilllibrary.Open(t.TempDir(), time.Now)

	_, report, err := Sync(context.Background(), lib, testFollow(t, lib, repo), checkout, commit, testOptions(t, true))
	if err != nil {
		t.Fatal(err)
	}
	if len(report.Refused) != 1 || report.Refused[0].Name != "alias" {
		t.Fatalf("report = %+v, want alias refused", report)
	}
	if len(report.Created) != 1 || report.Created[0] != "notes" {
		t.Fatalf("the other skill was not created: %+v", report)
	}
}
