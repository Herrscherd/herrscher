package sessiondiff

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func driverScript(t *testing.T, marker, output string) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the driver script is a POSIX shell script")
	}
	script := filepath.Join(t.TempDir(), "driver.sh")
	writeFile(t, script, "#!/bin/sh\necho fired >> '"+marker+"'\nprintf '%s\\n' '"+output+"'\n")
	if err := os.Chmod(script, 0o755); err != nil {
		t.Fatal(err)
	}
	return script
}

func isolateGitConfig(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
}

func assertNotFired(t *testing.T, marker, what string) {
	t.Helper()
	if _, err := os.Stat(marker); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("%s ran from the repository configuration (marker state: %v)", what, err)
	}
}

func TestDiffNeverRunsTheRepositoryExternalDiffDriver(t *testing.T) {
	isolateGitConfig(t)
	dir := newRepo(t)
	marker := filepath.Join(t.TempDir(), "external-ran")
	runGit(t, dir, "config", "diff.external", driverScript(t, marker, "EXTERNAL-OUTPUT"))
	writeFile(t, filepath.Join(dir, "a.txt"), "one\nchanged\n")

	changes, err := Diff(t.Context(), dir, "", DefaultLimits())
	assertNotFired(t, marker, "diff.external")
	if err != nil {
		t.Fatal(err)
	}
	a := fileNamed(t, changes, "a.txt")
	if !strings.HasPrefix(a.Patch, "diff --git ") || !strings.Contains(a.Patch, "+changed") || strings.Contains(a.Patch, "EXTERNAL-OUTPUT") {
		t.Fatalf("patch = %q, want the git patch and not the external driver output", a.Patch)
	}
	if a.Added != 1 {
		t.Fatalf("added = %d, want 1", a.Added)
	}
}

func TestDiffNeverRunsAnExternalDiffDriverFromAnIncludedConfig(t *testing.T) {
	isolateGitConfig(t)
	dir := newRepo(t)
	marker := filepath.Join(t.TempDir(), "included-external-ran")
	included := filepath.Join(t.TempDir(), "included.gitconfig")
	writeFile(t, included, "[diff]\n\texternal = "+driverScript(t, marker, "EXTERNAL-OUTPUT")+"\n")
	runGit(t, dir, "config", "include.path", included)
	writeFile(t, filepath.Join(dir, "a.txt"), "one\nchanged\n")

	changes, err := Diff(t.Context(), dir, "", DefaultLimits())
	assertNotFired(t, marker, "an included diff.external")
	if err != nil {
		t.Fatal(err)
	}
	a := fileNamed(t, changes, "a.txt")
	if !strings.HasPrefix(a.Patch, "diff --git ") || strings.Contains(a.Patch, "EXTERNAL-OUTPUT") {
		t.Fatalf("patch = %q, want the git patch and not the external driver output", a.Patch)
	}
}

func TestDiffNeverRunsTheRepositoryDiffCommand(t *testing.T) {
	isolateGitConfig(t)
	dir := newRepo(t)
	marker := filepath.Join(t.TempDir(), "command-ran")
	runGit(t, dir, "config", "diff.a.command", driverScript(t, marker, "COMMAND-OUTPUT"))
	writeFile(t, filepath.Join(dir, ".gitattributes"), "a.txt diff=a\n")
	writeFile(t, filepath.Join(dir, "a.txt"), "one\nchanged\n")

	changes, err := Diff(t.Context(), dir, "", DefaultLimits())
	assertNotFired(t, marker, "diff.<driver>.command")
	if err != nil {
		t.Fatal(err)
	}
	a := fileNamed(t, changes, "a.txt")
	if strings.Contains(a.Patch, "COMMAND-OUTPUT") || !strings.Contains(a.Patch, "+changed") {
		t.Fatalf("patch = %q, want the git patch and not the driver output", a.Patch)
	}
}

func TestDiffNeverRunsTheRepositoryCleanFilterOnUntrackedFiles(t *testing.T) {
	isolateGitConfig(t)
	dir := newRepo(t)
	marker := filepath.Join(t.TempDir(), "clean-ran")
	runGit(t, dir, "config", "filter.f.clean", driverScript(t, marker, "CLEAN-OUTPUT"))
	writeFile(t, filepath.Join(dir, ".gitattributes"), "x.bin filter=f\n")
	writeFile(t, filepath.Join(dir, "x.bin"), "raw\n")

	changes, err := Diff(t.Context(), dir, "", DefaultLimits())
	assertNotFired(t, marker, "filter.<driver>.clean")
	if err != nil {
		t.Fatal(err)
	}
	bin := fileNamed(t, changes, "x.bin")
	if bin.Fingerprint == "" {
		t.Fatal("fingerprint of x.bin is empty, the clean path was not exercised")
	}
}
