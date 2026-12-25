package skilllibrary

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func retireOf(t *testing.T, base, session string) ProjectionReport {
	t.Helper()
	report, err := RetireProjection(context.Background(), Projection{Base: base, Session: session, Dirs: projectionDirs()})
	if err != nil {
		t.Fatal(err)
	}
	return report
}

func assertGone(t *testing.T, path string) {
	t.Helper()
	if _, err := os.Lstat(path); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("%s still there, stat err = %v", path, err)
	}
}

func TestRetireRemovesACleanProjectionWithItsManifestAndLock(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	report := retireOf(t, base, "alpha")
	for _, name := range []string{"alpha", ".manifest-alpha.json", ".lock-alpha"} {
		assertGone(t, filepath.Join(base, name))
	}
	if len(report.SetAside) != 0 || len(report.Diverged) != 0 {
		t.Fatalf("clean projection reported: set aside = %v, diverged = %v", report.SetAside, report.Diverged)
	}
}

func TestRetireSetsAsideAChangedCopyAndReportsIt(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	writeText(t, copyPath(base, "alpha", testSkillsDir(), "web"), "hand edited")
	report := retireOf(t, base, "alpha")
	if got := keptText(t, base, "web-1"); got != "hand edited" {
		t.Fatalf("changed copy set aside as %q, want the hand edit byte for byte", got)
	}
	assertGone(t, filepath.Join(base, "alpha"))
	if !slices.Equal(report.SetAside, []string{".kept/alpha/web-1"}) {
		t.Fatalf("set aside = %v, want the kept copy reported", report.SetAside)
	}
}

func TestRetireKeepsTheChangedCopiesOfTwoSessionsOfTheSameName(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	for _, edit := range []string{"first edit", "second edit"} {
		projectSession(t, lib, base, "alpha", "web")
		writeText(t, copyPath(base, "alpha", testSkillsDir(), "web"), edit)
		retireOf(t, base, "alpha")
	}
	if got := keptText(t, base, "web-1"); got != "first edit" {
		t.Fatalf("first kept copy = %q", got)
	}
	if got := keptText(t, base, "web-2"); got != "second edit" {
		t.Fatalf("second kept copy = %q", got)
	}
}

func TestANewSessionOfTheSameNameStartsWithoutTheKeptCopy(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	writeText(t, copyPath(base, "alpha", testSkillsDir(), "web"), "hand edited")
	retireOf(t, base, "alpha")
	projectSession(t, lib, base, "alpha", "web")
	want := string(bodyNamed("web", "v1")["SKILL.md"].Data)
	if got := readText(t, copyPath(base, "alpha", testSkillsDir(), "web")); got != want {
		t.Fatalf("new session loaded %q, want the library's version 1", got)
	}
}

func TestASyncOfARemovedSessionDoesNotRecreateItsProjection(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	standings := activeWeb(t, lib)
	retireOf(t, base, "alpha")
	gone := Projection{Base: base, Session: "alpha", Dirs: projectionDirs(), Live: func() (bool, error) { return false, nil }}
	report, err := lib.Project(context.Background(), gone, standings)
	if err != nil {
		t.Fatalf("err = %v, want the stale sync to stop quietly", err)
	}
	if len(report.Diverged) != 0 || len(report.SetAside) != 0 {
		t.Fatalf("stale sync reported %+v", report)
	}
	assertGone(t, filepath.Join(base, "alpha"))
	assertGone(t, filepath.Join(base, ".manifest-alpha.json"))
}

func TestASyncThatCannotReadTheSessionStateWritesNothing(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	unreadable := errors.New("state unreadable")
	probe := Projection{Base: base, Session: "alpha", Dirs: projectionDirs(), Live: func() (bool, error) { return false, unreadable }}
	if _, err := lib.Project(context.Background(), probe, activeWeb(t, lib)); !errors.Is(err, unreadable) {
		t.Fatalf("err = %v, want the state error", err)
	}
	assertGone(t, filepath.Join(base, "alpha"))
}

func TestRetireAbandonedRetiresOnlyTheSessionsNoLongerNamed(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	projectSession(t, lib, base, "ghost", "web")
	retired, err := RetireAbandoned(context.Background(), base, projectionDirs(), func(name string) bool { return name == "alpha" })
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(retired, []string{"ghost"}) {
		t.Fatalf("retired = %v, want [ghost]", retired)
	}
	assertGone(t, filepath.Join(base, "ghost"))
	assertGone(t, filepath.Join(base, ".manifest-ghost.json"))
	if got := readText(t, copyPath(base, "alpha", testSkillsDir(), "web")); got == "" {
		t.Fatal("the living session's copy was removed")
	}
}

func TestRetireKeepsAChangedCopyWhenItCannotBeSetAside(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	edited := copyPath(base, "alpha", testSkillsDir(), "web")
	writeText(t, edited, "hand edited")
	writeText(t, filepath.Join(base, ".kept"), "blocks the kept directory")
	_, err := RetireProjection(context.Background(), Projection{Base: base, Session: "alpha", Dirs: projectionDirs()})
	if !errors.Is(err, ErrPathNotDirectory) {
		t.Fatalf("err = %v, want ErrPathNotDirectory reported", err)
	}
	if got := readText(t, edited); got != "hand edited" {
		t.Fatalf("changed copy = %q after a failed retirement, want it untouched", got)
	}
	if _, statErr := os.Lstat(filepath.Join(base, ".manifest-alpha.json")); statErr != nil {
		t.Fatalf("manifest removed after a failed retirement: %v", statErr)
	}
}

func TestRetireRefusesASessionNameStartingWithADot(t *testing.T) {
	_, err := RetireProjection(context.Background(), Projection{Base: projectionBase(t), Session: ".kept", Dirs: projectionDirs()})
	if !errors.Is(err, ErrHiddenSession) {
		t.Fatalf("err = %v, want ErrHiddenSession", err)
	}
}
