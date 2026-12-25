package skilllibrary

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestProjectionRefusesASessionNameStartingWithADot(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	for _, session := range []string{".kept", ".staging", ".hidden"} {
		_, err := lib.Project(context.Background(), Projection{Base: base, Session: session, Dirs: projectionDirs()}, activeWeb(t, lib))
		if !errors.Is(err, ErrHiddenSession) {
			t.Fatalf("session %q: err = %v, want ErrHiddenSession", session, err)
		}
	}
	if _, err := os.Lstat(filepath.Join(base, ".kept")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("the refused session created .kept, stat err = %v", err)
	}
}

func TestProjectionOfTwoSimultaneousSyncsOfOneSessionEndsConsistent(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	standings := activeWeb(t, lib)
	const syncs = 2
	errs := make([]error, syncs)
	var group sync.WaitGroup
	for index := range syncs {
		group.Add(1)
		go func() {
			defer group.Done()
			_, errs[index] = projectRaw(lib, base, standings)
		}()
	}
	group.Wait()
	if err := errors.Join(errs...); err != nil {
		t.Fatalf("simultaneous syncs failed: %v", err)
	}
	if got := readText(t, copyPath(base, "alpha", testSkillsDir(), "web")); got != string(bodyNamed("web", "v1")["SKILL.md"].Data) {
		t.Fatalf("copy after two syncs = %q", got)
	}
	if _, ok := alphaManifest(t, base)[copyKeyOf()]; !ok {
		t.Fatal("manifest lost the copy after two syncs")
	}
	if _, err := os.Lstat(filepath.Join(base, "alpha", ".staging")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("staging left behind, stat err = %v", err)
	}
}

func TestProjectionRefusesAKeptPathReplacedByAnotherEntry(t *testing.T) {
	replacements := map[string]func(t *testing.T, base, outsideDir string){
		"kept is a symlink": func(t *testing.T, base, outsideDir string) {
			t.Helper()
			if err := os.Symlink(outsideDir, filepath.Join(base, ".kept")); err != nil {
				t.Fatal(err)
			}
		},
		"kept is a file": func(t *testing.T, base, _ string) {
			t.Helper()
			writeText(t, filepath.Join(base, ".kept"), "x")
		},
		"kept/alpha is a symlink": func(t *testing.T, base, outsideDir string) {
			t.Helper()
			mkdirOrFatal(t, filepath.Join(base, ".kept"))
			if err := os.Symlink(outsideDir, filepath.Join(base, ".kept", "alpha")); err != nil {
				t.Fatal(err)
			}
		},
		"kept/alpha is a file": func(t *testing.T, base, _ string) {
			t.Helper()
			mkdirOrFatal(t, filepath.Join(base, ".kept"))
			writeText(t, filepath.Join(base, ".kept", "alpha"), "x")
		},
	}
	for name, replace := range replacements {
		t.Run(name, func(t *testing.T) {
			lib, _ := libraryWithSkills(t, "web")
			base := projectionBase(t)
			projectSession(t, lib, base, "alpha", "web")
			writeText(t, copyPath(base, "alpha", testSkillsDir(), "web"), "hand edited")
			outsideDir := t.TempDir()
			replace(t, base, outsideDir)
			_, err := projectRaw(lib, base, inactiveWeb(t, lib))
			if !errors.Is(err, ErrPathNotDirectory) {
				t.Fatalf("err = %v, want ErrPathNotDirectory", err)
			}
			if got := readText(t, copyPath(base, "alpha", testSkillsDir(), "web")); got != "hand edited" {
				t.Fatalf("hand-edited copy moved or changed: %q", got)
			}
			entries, readErr := os.ReadDir(outsideDir)
			if readErr != nil || len(entries) != 0 {
				t.Fatalf("a copy was written outside the projection: entries = %v, err = %v", entries, readErr)
			}
		})
	}
}

func TestProjectionOfARelaunchedSessionRestoresItsCopies(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	if err := os.RemoveAll(filepath.Join(base, "alpha")); err != nil {
		t.Fatal(err)
	}
	report, err := projectRaw(lib, base, activeWeb(t, lib))
	if err != nil {
		t.Fatalf("relaunch: err = %v", err)
	}
	if len(report.Diverged) != 0 || len(report.SetAside) != 0 {
		t.Fatalf("relaunch report = %+v, want nothing reported", report)
	}
	for _, dir := range projectionDirs() {
		if got := readText(t, copyPath(base, "alpha", dir, "web")); got != string(bodyNamed("web", "v1")["SKILL.md"].Data) {
			t.Fatalf("%s copy after relaunch = %q", dir, got)
		}
	}
	if _, ok := alphaManifest(t, base)[copyKeyOf()]; !ok {
		t.Fatal("manifest lost the copy across the relaunch")
	}
}

func mkdirOrFatal(t *testing.T, dir string) {
	t.Helper()
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
}
