package skilllibrary

import (
	"bytes"
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func testSkillsDir() string {
	return filepath.Join(".testbackend", "skills")
}

func projectionDirs() []string {
	return []string{testSkillsDir(), filepath.Join(".testbackend", "alt")}
}

func projectionBase(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "skill-projection")
}

func projectSession(t *testing.T, lib *Library, base, session string, names ...string) ProjectionReport {
	t.Helper()
	uses := make([]Activation, 0, len(names))
	for _, name := range names {
		uses = append(uses, Activation{Name: name})
	}
	standings, err := Standings(lib, uses, t.TempDir(), anyoneVisible)
	if err != nil {
		t.Fatal(err)
	}
	report, err := lib.Project(context.Background(), Projection{Base: base, Session: session, Dirs: projectionDirs()}, standings)
	if err != nil {
		t.Fatal(err)
	}
	return report
}

func copyPath(base, session, dir, name string) string {
	return filepath.Join(base, session, dir, name, "SKILL.md")
}

func readText(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func addWebV2(t *testing.T, lib *Library) {
	t.Helper()
	if _, _, err := lib.AddVersion(context.Background(), "web", 1, mustAuthor(t), bodyNamed("web", "v2"), "", nil); err != nil {
		t.Fatal(err)
	}
}

func TestProjectionWritesAnActiveSkillIntoEachDeclaredDirectory(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	want := string(bodyNamed("web", "v1")["SKILL.md"].Data)
	for _, dir := range projectionDirs() {
		if got := readText(t, copyPath(base, "alpha", dir, "web")); got != want {
			t.Fatalf("%s SKILL.md = %q, want the library's version 1", dir, got)
		}
	}
}

func TestProjectionCarriesTheAnnexFilesOfTheVersion(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	root := filepath.Join(base, "alpha", testSkillsDir(), "web")
	for name, file := range bodyNamed("web", "v1") {
		got, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			t.Fatalf("%s not projected: %v", name, err)
		}
		if !bytes.Equal(got, file.Data) {
			t.Fatalf("%s = %q, want %q", name, got, file.Data)
		}
	}
}

func TestProjectionFollowsANewVersionAndARollback(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	addWebV2(t, lib)
	projectSession(t, lib, base, "alpha", "web")
	if got := readText(t, copyPath(base, "alpha", testSkillsDir(), "web")); !strings.Contains(got, "v2") {
		t.Fatalf("after a new version the copy says %q, want v2", got)
	}
	if _, _, err := lib.Revert(context.Background(), "web", 1, 2, mustAuthor(t), "", nil); err != nil {
		t.Fatal(err)
	}
	projectSession(t, lib, base, "alpha", "web")
	if got := readText(t, copyPath(base, "alpha", testSkillsDir(), "web")); !strings.Contains(got, "v1") || strings.Contains(got, "v2") {
		t.Fatalf("after a rollback the copy says %q, want v1", got)
	}
}

func TestProjectionRemovesACleanCopyWhenTheSkillIsDeactivated(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	report := projectSession(t, lib, base, "alpha")
	if len(report.Diverged) != 0 {
		t.Fatalf("a clean copy is reported as diverged: %v", report.Diverged)
	}
	if _, err := os.Stat(filepath.Join(base, "alpha", testSkillsDir(), "web")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("deactivated copy still present, stat err = %v", err)
	}
}

func TestProjectionNeverOverwritesAHandEditedCopyAndSetsItAsideWhenInactive(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	edited := copyPath(base, "alpha", testSkillsDir(), "web")
	if err := os.WriteFile(edited, []byte("hand edited"), 0o600); err != nil {
		t.Fatal(err)
	}
	addWebV2(t, lib)
	report := projectSession(t, lib, base, "alpha", "web")
	if got := readText(t, edited); got != "hand edited" {
		t.Fatalf("hand-edited copy overwritten: %q", got)
	}
	if !slices.Contains(report.Diverged, ".testbackend/skills/web") {
		t.Fatalf("hand-edited copy not reported, diverged = %v", report.Diverged)
	}
	report = projectSession(t, lib, base, "alpha")
	if _, err := os.Lstat(edited); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("hand-edited copy still in the provider's directory after deactivation, stat err = %v", err)
	}
	if got := readText(t, filepath.Join(base, ".kept", "alpha", "web-1", MarkdownFile)); got != "hand edited" {
		t.Fatalf("hand-edited copy not set aside byte for byte: %q", got)
	}
	if !slices.Equal(report.SetAside, []string{".kept/alpha/web-1"}) || len(report.Diverged) != 0 {
		t.Fatalf("set aside = %v, diverged = %v after deactivation", report.SetAside, report.Diverged)
	}
}

func TestProjectionLeavesAnUnchangedCopyAlone(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	edited := copyPath(base, "alpha", testSkillsDir(), "web")
	before, err := os.Stat(edited)
	if err != nil {
		t.Fatal(err)
	}
	projectSession(t, lib, base, "alpha", "web")
	after, err := os.Stat(edited)
	if err != nil {
		t.Fatal(err)
	}
	if !after.ModTime().Equal(before.ModTime()) {
		t.Fatalf("unchanged copy rewritten: mtime %v became %v", before.ModTime(), after.ModTime())
	}
}

func TestProjectionReportsASymlinkAtTheDestinationAndLeavesItAlone(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	outside := t.TempDir()
	skills := filepath.Join(base, "alpha", testSkillsDir())
	if err := os.MkdirAll(skills, 0o700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(skills, "web")
	if err := os.Symlink(outside, link); err != nil {
		t.Fatal(err)
	}
	report := projectSession(t, lib, base, "alpha", "web")
	entries, err := os.ReadDir(outside)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("a symlink was followed: %d entries written outside the projection", len(entries))
	}
	if target, err := os.Readlink(link); err != nil || target != outside {
		t.Fatalf("symlink changed: %q, %v", target, err)
	}
	if !slices.Contains(report.Diverged, ".testbackend/skills/web") {
		t.Fatalf("symlink at the destination not reported, diverged = %v", report.Diverged)
	}
}

func TestProjectionRefusesToWriteThroughAnIntermediateSymlink(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	outside := t.TempDir()
	session := filepath.Join(base, "alpha")
	if err := os.MkdirAll(session, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(session, ".testbackend")); err != nil {
		t.Fatal(err)
	}
	standings, err := Standings(lib, []Activation{{Name: "web"}}, t.TempDir(), anyoneVisible)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = lib.Project(context.Background(), Projection{Base: base, Session: "alpha", Dirs: projectionDirs()}, standings); err == nil {
		t.Fatal("projection through a symlinked parent succeeded")
	}
	entries, err := os.ReadDir(outside)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("files written through a symlinked parent: %d entries outside", len(entries))
	}
}

func TestProjectionSetsAsideAnUnreadableManifestAndProjectsInTheSameTour(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	writeText(t, copyPath(base, "alpha", testSkillsDir(), "web"), "hand edited")
	writeText(t, filepath.Join(base, ".manifest-alpha.json"), "{not json")
	standings, err := Standings(lib, []Activation{{Name: "web"}}, t.TempDir(), anyoneVisible)
	if err != nil {
		t.Fatal(err)
	}
	report, err := lib.Project(context.Background(), Projection{Base: base, Session: "alpha", Dirs: projectionDirs()}, standings)
	if err != nil {
		t.Fatalf("err = %v, want the projection to go on in the same tour", err)
	}
	if got := readText(t, filepath.Join(base, ".kept", "alpha", ".manifest-alpha.json-1")); got != "{not json" {
		t.Fatalf("unreadable manifest kept as %q, want it byte for byte", got)
	}
	if got := keptText(t, base, "web-1"); got != "hand edited" {
		t.Fatalf("the changed copy kept as %q, want the hand edit byte for byte", got)
	}
	if got := readText(t, copyPath(base, "alpha", testSkillsDir(), "web")); got == "hand edited" {
		t.Fatal("the copy under the unreadable manifest was not projected again")
	}
	if len(report.SetAside) == 0 {
		t.Fatal("the set-aside copies are not reported")
	}
}

func TestAnUnreadableManifestThatCannotBeSetAsideProjectsNothing(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	writeText(t, filepath.Join(base, ".manifest-alpha.json"), "{not json")
	writeText(t, filepath.Join(base, ".kept"), "blocks the kept directory")
	standings, err := Standings(lib, []Activation{{Name: "web"}}, t.TempDir(), anyoneVisible)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lib.Project(context.Background(), Projection{Base: base, Session: "alpha", Dirs: projectionDirs()}, standings); !errors.Is(err, ErrPathNotDirectory) {
		t.Fatalf("err = %v, want ErrPathNotDirectory when the manifest cannot be set aside", err)
	}
	if got := readText(t, filepath.Join(base, ".manifest-alpha.json")); got != "{not json" {
		t.Fatalf("manifest changed to %q, want it left as it was", got)
	}
	if _, err := os.Stat(copyPath(base, "alpha", testSkillsDir(), "web")); err != nil {
		t.Fatalf("the copy was removed, stat err = %v", err)
	}
}

func TestProjectionKeepsTwoSessionsApart(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web", "pdf-fill")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web", "pdf-fill")
	projectSession(t, lib, base, "beta", "web")
	if _, err := os.Stat(copyPath(base, "beta", testSkillsDir(), "pdf-fill")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("beta received alpha's activation, stat err = %v", err)
	}
	projectSession(t, lib, base, "beta")
	if _, err := os.Stat(copyPath(base, "alpha", testSkillsDir(), "web")); err != nil {
		t.Fatalf("deactivating in beta removed alpha's copy: %v", err)
	}
}

func TestProjectionOfAnInvisibleSkillIsEmpty(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	nobody := func(Owner) bool { return false }
	standings, err := Standings(lib, []Activation{{Name: "web"}}, t.TempDir(), nobody)
	if err != nil {
		t.Fatal(err)
	}
	if got := standingNamed(t, standings, "web").Reason; got != ReasonNotVisible {
		t.Fatalf("reason = %v, want ReasonNotVisible", got)
	}
	if _, err := lib.Project(context.Background(), Projection{Base: base, Session: "alpha", Dirs: projectionDirs()}, standings); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(copyPath(base, "alpha", testSkillsDir(), "web")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("invisible skill projected, stat err = %v", err)
	}
}

func TestProjectionRejectsASessionNameThatIsNotLocal(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	_, err := lib.Project(context.Background(), Projection{Base: projectionBase(t), Session: "../escape", Dirs: projectionDirs()}, nil)
	if err == nil {
		t.Fatal("a session name leaving the projection root was accepted")
	}
}
