package gitenv_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func buildChain(t *testing.T, levels int) string {
	t.Helper()
	child := gitenvtest.NewRepo(t, "main")
	writeFixture(t, filepath.Join(child, ".gitattributes"), "*.txt filter=trap\n")
	writeFixture(t, filepath.Join(child, "f.txt"), "abcdefg\n")
	gitenvtest.Git(t, child, "add", ".")
	gitenvtest.Git(t, child, "commit", "-q", "-m", "leaf")
	for range levels {
		parent := gitenvtest.NewRepo(t, "main")
		mustGit(t, parent, "-c", "protocol.file.allow=always", "submodule", "add", child, "s")
		gitenvtest.Git(t, parent, "commit", "-q", "-m", "link")
		child = parent
	}
	return child
}

func cloneOfChain(t *testing.T, levels int) string {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", writeGlobalConfig(t, "[protocol \"file\"]\n\tallow = always\n"))
	source := buildChain(t, levels)
	dir := filepath.Join(t.TempDir(), "clone")
	if out, err := exec.CommandContext(t.Context(), "git", "clone", "-q", "--recurse-submodules", source, dir).CombinedOutput(); err != nil {
		t.Fatalf("clone --recurse-submodules: %v\n%s", err, out)
	}
	return dir
}

func TestStatusFromASubdirectoryDoesNotRunTheCleanFilterOfASubmodule(t *testing.T) {
	isolateGitConfig(t)
	fixture := newSubmoduleFixture(t, 1)
	clone := fixture.clones[0]
	sub := filepath.Join(clone, "sub")
	gitenvtest.Git(t, sub, "config", "--unset", "remote.origin.uploadpack")
	clean := filepath.Join(t.TempDir(), "clean.sh")
	writeExecutable(t, clean, "#!/bin/sh\necho fired >> '"+fixture.marker+"'\ncat\n")
	gitenvtest.Git(t, sub, "config", "filter.trap.clean", clean)
	writeFixture(t, filepath.Join(sub, "f.txt"), "zzzzzzz\n")
	dir := filepath.Join(clone, "dir")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	writeFixture(t, filepath.Join(dir, "g.txt"), "x\n")
	rawGit(t, dir, "status", "--porcelain")
	if !fired(fixture.marker) {
		t.Fatal("control: raw git status from a subdirectory did not run the clean filter of the root submodule")
	}
	removeMarker(t, fixture.marker)
	if err := gitenv.Command(t.Context(), "-C", dir, "status", "--porcelain").Run(); err != nil {
		t.Fatalf("status from a subdirectory: %v", err)
	}
	if fired(fixture.marker) {
		t.Fatal("status from a subdirectory ran the clean filter of a submodule at the root")
	}
}

func TestStatusDoesNotRunTheCleanFilterOfASubmoduleTwoLevelsDown(t *testing.T) {
	isolateGitConfig(t)
	top := cloneOfChain(t, 2)
	leaf := filepath.Join(top, "s", "s")
	marker := filepath.Join(t.TempDir(), "fired")
	clean := filepath.Join(t.TempDir(), "clean.sh")
	writeExecutable(t, clean, "#!/bin/sh\necho fired >> '"+marker+"'\ncat\n")
	gitenvtest.Git(t, leaf, "config", "filter.trap.clean", clean)
	writeFixture(t, filepath.Join(leaf, "f.txt"), "zzzzzzz\n")
	rawGit(t, top, "status", "--porcelain")
	if !fired(marker) {
		t.Fatal("control: raw git status did not run the clean filter two submodules down")
	}
	removeMarker(t, marker)
	if err := gitenv.Command(t.Context(), "-C", top, "status", "--porcelain").Run(); err != nil {
		t.Fatalf("status: %v", err)
	}
	if fired(marker) {
		t.Fatal("git status of the repo ran the clean filter of a submodule two levels down")
	}
}

func TestStatusIgnoresPathspecVariablesInheritedFromTheEnvironment(t *testing.T) {
	for _, name := range []string{"GIT_LITERAL_PATHSPECS", "GIT_GLOB_PATHSPECS", "GIT_NOGLOB_PATHSPECS", "GIT_ICASE_PATHSPECS"} {
		t.Run(name, func(t *testing.T) {
			isolateGitConfig(t)
			fixture := newSubmoduleFixture(t, 1)
			clone := fixture.clones[0]
			gitenvtest.Git(t, filepath.Join(clone, "sub"), "config", "--unset", "remote.origin.uploadpack")
			clean := filepath.Join(t.TempDir(), "clean.sh")
			writeExecutable(t, clean, "#!/bin/sh\necho fired >> '"+fixture.marker+"'\ncat\n")
			gitenvtest.Git(t, filepath.Join(clone, "sub"), "config", "filter.trap.clean", clean)
			writeFixture(t, filepath.Join(clone, "sub", "f.txt"), "zzzzzzz\n")
			t.Setenv(name, "1")
			rawGit(t, clone, "status", "--porcelain")
			if !fired(fixture.marker) {
				t.Fatalf("control: raw git status with %s did not run the clean filter of the submodule", name)
			}
			removeMarker(t, fixture.marker)
			if err := gitenv.Command(t.Context(), "-C", clone, "status", "--porcelain").Run(); err != nil {
				t.Fatalf("status with %s in the environment: %v", name, err)
			}
			if fired(fixture.marker) {
				t.Fatalf("status with %s inherited from the environment did not descend into the submodule's filter scope", name)
			}
		})
	}
}

func TestStatusRefusesSeventeenNestedSubmoduleLevels(t *testing.T) {
	isolateGitConfig(t)
	top := cloneOfChain(t, 17)
	requireRefusal(t, gitenv.Command(t.Context(), "-C", top, "status", "--porcelain"), "nested too deeply")
}

func TestStatusAcceptsSixteenNestedSubmoduleLevels(t *testing.T) {
	isolateGitConfig(t)
	top := cloneOfChain(t, 16)
	if err := gitenv.Command(t.Context(), "-C", top, "status", "--porcelain").Run(); err != nil {
		t.Fatalf("status of sixteen nested levels: %v", err)
	}
}

func TestStatusOfARepoWithoutSubmodulesListsItsSettingsOnce(t *testing.T) {
	isolateGitConfig(t)
	repo := gitenvtest.NewRepo(t, "main")
	writeFixture(t, filepath.Join(repo, "f.txt"), "x\n")
	gitenvtest.Git(t, repo, "add", ".")
	gitenvtest.Git(t, repo, "commit", "-q", "-m", "one")
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(t.TempDir(), "calls")
	shimDir := t.TempDir()
	writeExecutable(t, filepath.Join(shimDir, "git"), "#!/bin/sh\necho \"$*\" >> '"+logPath+"'\nexec '"+realGit+"' \"$@\"\n")
	t.Setenv("PATH", shimDir+string(os.PathListSeparator)+os.Getenv("PATH"))
	requireOutcome(t, gitenv.Command(t.Context(), "-C", repo, "status", "--porcelain"), "")
	raw, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	calls := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(calls) != 3 {
		t.Fatalf("git processes = %d, want 3 (config, ls-files, status): %q", len(calls), calls)
	}
	if !strings.Contains(calls[1], "ls-files") {
		t.Fatalf("second process = %q, want the gitlink listing", calls[1])
	}
	for _, call := range calls {
		if strings.Contains(call, "rev-parse") {
			t.Fatalf("a repo without gitlinks ran %q", call)
		}
	}
}
