package skilllibrary

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/Herrscherd/herrscher/core/skills"
)

func copyDirOf(base string) string {
	return filepath.Join(base, "alpha", testSkillsDir(), "web")
}

func activeWeb(t *testing.T, lib *Library) []Standing {
	t.Helper()
	standings, err := Standings(lib, []Activation{{Name: "web"}}, t.TempDir(), anyoneVisible)
	if err != nil {
		t.Fatal(err)
	}
	return standings
}

func inactiveWeb(t *testing.T, lib *Library) []Standing {
	t.Helper()
	standings, err := Standings(lib, nil, t.TempDir(), anyoneVisible)
	if err != nil {
		t.Fatal(err)
	}
	return standings
}

func projectRaw(lib *Library, base string, standings []Standing) (ProjectionReport, error) {
	return lib.Project(context.Background(), Projection{Base: base, Session: "alpha", Dirs: projectionDirs()}, standings)
}

func linkInCopy(t *testing.T, base, target string) string {
	t.Helper()
	link := filepath.Join(copyDirOf(base), "scripts", "alias")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	return link
}

func assertLinkStillThere(t *testing.T, link string) {
	t.Helper()
	info, err := os.Lstat(link)
	if err != nil {
		t.Fatalf("link moved or removed: %v", err)
	}
	if info.Mode()&fs.ModeSymlink == 0 {
		t.Fatalf("%s is no longer a symbolic link", link)
	}
}

func TestProjectionKeepsAnActiveCopyThatHoldsALinkAndReportsIt(t *testing.T) {
	for _, outside := range []bool{false, true} {
		t.Run(fmt.Sprintf("outside=%t", outside), func(t *testing.T) {
			lib, _ := libraryWithSkills(t, "web")
			base := projectionBase(t)
			projectSession(t, lib, base, "alpha", "web")
			target := "../SKILL.md"
			if outside {
				target = filepath.Join(t.TempDir(), "elsewhere")
			}
			link := linkInCopy(t, base, target)
			report, err := projectRaw(lib, base, activeWeb(t, lib))
			if err != nil {
				t.Fatalf("err = %v, want none: a link is a modification, not an error", err)
			}
			if !slices.Contains(report.Diverged, copyKeyOf()) || len(report.SetAside) != 0 {
				t.Fatalf("diverged = %v, set aside = %v", report.Diverged, report.SetAside)
			}
			assertLinkStillThere(t, link)
		})
	}
}

func TestProjectionSetsAsideACopyThatHoldsALinkWhenItsSkillIsInactive(t *testing.T) {
	for _, outside := range []bool{false, true} {
		t.Run(fmt.Sprintf("outside=%t", outside), func(t *testing.T) {
			lib, _ := libraryWithSkills(t, "web")
			base := projectionBase(t)
			projectSession(t, lib, base, "alpha", "web")
			target := "../SKILL.md"
			if outside {
				target = filepath.Join(t.TempDir(), "elsewhere")
			}
			linkInCopy(t, base, target)
			report, err := projectRaw(lib, base, inactiveWeb(t, lib))
			if err != nil {
				t.Fatalf("err = %v, want none", err)
			}
			if !slices.Equal(report.SetAside, []string{".kept/alpha/web-1"}) {
				t.Fatalf("set aside = %v, want the copy under .kept/alpha/web-1", report.SetAside)
			}
			assertLinkStillThere(t, filepath.Join(base, ".kept", "alpha", "web-1", "scripts", "alias"))
			if _, statErr := os.Lstat(copyDirOf(base)); !errors.Is(statErr, fs.ErrNotExist) {
				t.Fatalf("copy still in the session directory, stat err = %v", statErr)
			}
		})
	}
}

func TestProjectionTreatsACopyBeyondTheLibraryLimitsAsModified(t *testing.T) {
	cases := map[string]func(t *testing.T, dir string){
		"too many files": func(t *testing.T, dir string) {
			t.Helper()
			for index := range skills.MaxSkillFiles {
				writeText(t, filepath.Join(dir, fmt.Sprintf("extra-%d", index)), "x")
			}
		},
		"a file too large": func(t *testing.T, dir string) {
			t.Helper()
			writeText(t, filepath.Join(dir, "big"), string(make([]byte, skills.MaxSkillFileBytes+1)))
		},
		"too many bytes": func(t *testing.T, dir string) {
			t.Helper()
			for index := range 5 {
				writeText(t, filepath.Join(dir, fmt.Sprintf("part-%d", index)), string(make([]byte, skills.MaxSkillFileBytes)))
			}
		},
	}
	for name, grow := range cases {
		t.Run(name, func(t *testing.T) {
			lib, _ := libraryWithSkills(t, "web")
			base := projectionBase(t)
			projectSession(t, lib, base, "alpha", "web")
			grow(t, copyDirOf(base))
			report, err := projectRaw(lib, base, activeWeb(t, lib))
			if err != nil {
				t.Fatalf("err = %v, want none", err)
			}
			if !slices.Contains(report.Diverged, copyKeyOf()) {
				t.Fatalf("diverged = %v, want the oversized copy kept and reported", report.Diverged)
			}
			if _, statErr := os.Stat(copyDirOf(base)); statErr != nil {
				t.Fatalf("oversized copy moved: %v", statErr)
			}
		})
	}
}

func TestProjectionReportsAnUnreadableEntryAndStillDecidesTheCopy(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes do not hide a file from its owner on windows")
	}
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	unreadable := filepath.Join(copyDirOf(base), "scripts", "run.sh")
	if err := os.Chmod(unreadable, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(unreadable, 0o600); err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Error(err)
		}
	})
	if _, err := os.ReadFile(unreadable); err == nil {
		t.Skip("the test user reads a file with no permission bits")
	}
	report, err := projectRaw(lib, base, activeWeb(t, lib))
	if !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("err = %v, want the read error logged as ErrPermission", err)
	}
	if !slices.Contains(report.Diverged, copyKeyOf()) {
		t.Fatalf("diverged = %v, want the active copy kept", report.Diverged)
	}
	if _, statErr := os.Stat(unreadable); statErr != nil {
		t.Fatalf("active copy changed: %v", statErr)
	}
	report, err = projectRaw(lib, base, inactiveWeb(t, lib))
	if !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("err = %v, want the read error logged as ErrPermission", err)
	}
	if !slices.Equal(report.SetAside, []string{".kept/alpha/web-1"}) {
		t.Fatalf("set aside = %v, want the unreadable copy set aside", report.SetAside)
	}
}

func TestProjectionLeavesACopyAloneWhenItCannotBeStatted(t *testing.T) {
	lib, _ := libraryWithSkills(t, "web")
	base := projectionBase(t)
	projectSession(t, lib, base, "alpha", "web")
	root, err := os.OpenRoot(base)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { closeRoot(t, root) })
	sess, err := root.OpenRoot("alpha")
	if err != nil {
		t.Fatal(err)
	}
	if err := sess.Close(); err != nil {
		t.Fatal(err)
	}
	copies := sessionCopies{base: root, sess: sess, name: "alpha", held: alphaManifest(t, base), next: manifest{}}
	outcome, dropErr := dropOne(copies, copyKeyOf())
	if dropErr == nil {
		t.Fatal("err = nil, want the failed status of the copy returned")
	}
	if outcome.released || outcome.setAside != "" {
		t.Fatalf("outcome = %+v, want nothing released or moved", outcome)
	}
	if _, statErr := os.Stat(copyDirOf(base)); statErr != nil {
		t.Fatalf("copy moved although it could not be statted: %v", statErr)
	}
}

func copyKeyOf() string {
	return path.Join(projectionDirs()[0], "web")
}
