package skilllibrary

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/internal/filelock"
)

func retireOf(t *testing.T, base string) ProjectionReport {
	t.Helper()
	report, err := RetireProjection(context.Background(), Projection{Base: base, Session: "alpha", Dirs: projectionDirs()})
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
	report := retireOf(t, base)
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
	report := retireOf(t, base)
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
		retireOf(t, base)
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
	retireOf(t, base)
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
	retireOf(t, base)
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
	outcomes, err := RetireAbandoned(context.Background(), base, projectionDirs(), func(name string) bool { return name == "alpha" }, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if got := retiredNames(outcomes); !slices.Equal(got, []string{"ghost"}) {
		t.Fatalf("retired = %v, want [ghost]", got)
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

func retiredNames(outcomes []Retirement) []string {
	var names []string
	for _, outcome := range outcomes {
		if outcome.Err == nil {
			names = append(names, outcome.Session)
		}
	}
	return names
}

func TestRetireKeepsStrayFilesAndUndeclaredDirectoriesAndDropsEmptyOnes(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	writeText(t, filepath.Join(base, "alpha", "stray.txt"), "left at the root")
	if err := os.MkdirAll(filepath.Join(base, "alpha", "other"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeText(t, filepath.Join(base, "alpha", "other", "inner.txt"), "under an undeclared dir")
	if err := os.MkdirAll(filepath.Join(base, "alpha", "empty", "deeper"), 0o700); err != nil {
		t.Fatal(err)
	}
	report := retireOf(t, base)
	if got := readText(t, filepath.Join(base, ".kept", "alpha", "stray.txt-1")); got != "left at the root" {
		t.Fatalf("stray file kept as %q, want it byte for byte", got)
	}
	if got := readText(t, filepath.Join(base, ".kept", "alpha", "other-1", "inner.txt")); got != "under an undeclared dir" {
		t.Fatalf("undeclared directory kept as %q, want its file byte for byte", got)
	}
	assertGone(t, filepath.Join(base, ".kept", "alpha", "empty-1"))
	assertGone(t, filepath.Join(base, "alpha"))
	for _, want := range []string{".kept/alpha/stray.txt-1", ".kept/alpha/other-1"} {
		if !slices.Contains(report.SetAside, want) {
			t.Fatalf("set aside = %v, want %s reported", report.SetAside, want)
		}
	}
}

func TestRetireTouchesNothingWhileTheSessionIsLiveAgain(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	edited := copyPath(base, "alpha", testSkillsDir(), "web")
	writeText(t, edited, "hand edited")
	live := Projection{Base: base, Session: "alpha", Dirs: projectionDirs(), Live: func() (bool, error) { return true, nil }}
	report, err := RetireProjection(context.Background(), live)
	if err != nil {
		t.Fatal(err)
	}
	if len(report.SetAside) != 0 {
		t.Fatalf("live session reported set aside %v", report.SetAside)
	}
	if got := readText(t, edited); got != "hand edited" {
		t.Fatalf("live session's copy = %q, want it untouched", got)
	}
	if _, err := os.Lstat(filepath.Join(base, ".manifest-alpha.json")); err != nil {
		t.Fatalf("manifest of a live session removed: %v", err)
	}
}

func TestRetireWaitsForTheProjectionLockOnlyUntilItsContextEnds(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	root, err := os.OpenRoot(base)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if closeErr := root.Close(); closeErr != nil {
			t.Error(closeErr)
		}
	})
	unlock, err := filelock.AcquireIn(context.Background(), root, ".lock-alpha")
	if err != nil {
		t.Fatal(err)
	}
	defer unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	_, err = RetireProjection(ctx, Projection{Base: base, Session: "alpha", Dirs: projectionDirs()})
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want the context's deadline while the lock is held", err)
	}
	if _, statErr := os.Lstat(filepath.Join(base, "alpha")); statErr != nil {
		t.Fatalf("session directory removed while the lock was held: %v", statErr)
	}
}

func TestRetireWithAnUnreadableManifestSetsEverythingAsideAndDeletesNothing(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	writeText(t, copyPath(base, "alpha", testSkillsDir(), "web"), "hand edited")
	writeText(t, filepath.Join(base, ".manifest-alpha.json"), "{not json")
	writeText(t, filepath.Join(base, "alpha", "stray.txt"), "left at the root")
	report := retireOf(t, base)
	if got := keptText(t, base, "web-1"); got != "hand edited" {
		t.Fatalf("copy kept as %q, want the hand edit byte for byte", got)
	}
	if got := readText(t, filepath.Join(base, ".kept", "alpha", ".manifest-alpha.json-1")); got != "{not json" {
		t.Fatalf("unreadable manifest kept as %q, want it byte for byte", got)
	}
	if got := readText(t, filepath.Join(base, ".kept", "alpha", "stray.txt-1")); got != "left at the root" {
		t.Fatalf("stray file kept as %q", got)
	}
	assertGone(t, filepath.Join(base, ".manifest-alpha.json"))
	assertGone(t, filepath.Join(base, "alpha"))
	if len(report.SetAside) != 4 {
		t.Fatalf("set aside = %v, want the manifest, the copy under each declared directory and the stray file reported", report.SetAside)
	}
}

func TestRetireAbandonedGoesOnPastASessionThatFails(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	writeText(t, copyPath(base, "alpha", testSkillsDir(), "web"), "hand edited")
	projectSession(t, lib, base, "beta", "web")
	writeText(t, filepath.Join(base, ".kept"), "blocks the kept directory")
	outcomes, err := RetireAbandoned(context.Background(), base, projectionDirs(), func(string) bool { return false }, time.Minute)
	if err != nil {
		t.Fatalf("listing error = %v, want none", err)
	}
	if got := retiredNames(outcomes); !slices.Equal(got, []string{"beta"}) {
		t.Fatalf("retired = %v, want only beta: the failed alpha is not retired", got)
	}
	var alphaErr error
	for _, outcome := range outcomes {
		if outcome.Session == "alpha" {
			alphaErr = outcome.Err
		}
	}
	if !errors.Is(alphaErr, ErrPathNotDirectory) {
		t.Fatalf("alpha err = %v, want ErrPathNotDirectory", alphaErr)
	}
	assertGone(t, filepath.Join(base, "beta"))
	if got := readText(t, copyPath(base, "alpha", testSkillsDir(), "web")); got != "hand edited" {
		t.Fatalf("failed session's copy = %q, want it untouched", got)
	}
}

func TestAbandonedSessionsReportsAFailedListing(t *testing.T) {
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := root.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := abandonedSessions(root); err == nil {
		t.Fatal("a failed listing returned no error")
	}
}

func TestAnUnreadableManifestWhoseDirectoryCannotBeRetiredSetsTheWholeDirectoryAside(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	writeText(t, filepath.Join(base, ".manifest-alpha.json"), "{not json")
	if err := os.RemoveAll(filepath.Join(base, "alpha")); err != nil {
		t.Fatal(err)
	}
	writeText(t, filepath.Join(base, "alpha"), "a file where the session directory was")
	standings := activeWeb(t, lib)
	report, err := lib.Project(context.Background(), Projection{Base: base, Session: "alpha", Dirs: projectionDirs()}, standings)
	if err == nil {
		t.Fatal("err = nil, want the failed retirement returned")
	}
	if !slices.Contains(report.SetAside, ".kept/alpha/alpha-1") {
		t.Fatalf("set aside = %v, want the blocking entry reported", report.SetAside)
	}
	assertGone(t, filepath.Join(base, "alpha"))
	if got := readText(t, filepath.Join(base, ".kept", "alpha", "alpha-1")); got != "a file where the session directory was" {
		t.Fatalf("set-aside entry kept as %q", got)
	}
	projectAs(t, lib, base, "")
	if _, err := os.Stat(copyPath(base, "alpha", testSkillsDir(), "web")); err != nil {
		t.Fatalf("the next tour did not project the skill, stat err = %v", err)
	}
}
