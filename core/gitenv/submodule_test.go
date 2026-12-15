package gitenv_test

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

type submoduleFixture struct {
	marker string
	super  string
	sub    string
	clones []string
}

func newSubmoduleFixture(t *testing.T, clones int) submoduleFixture {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", writeGlobalConfig(t, "[protocol \"file\"]\n\tallow = always\n"))
	fixture := submoduleFixture{marker: filepath.Join(t.TempDir(), "fired")}
	fixture.sub = gitenvtest.NewRepo(t, "main")
	writeFixture(t, filepath.Join(fixture.sub, ".gitattributes"), "*.txt filter=trap\n")
	advanceOrigin(t, fixture.sub, "sub-one")
	fixture.super = gitenvtest.NewRepo(t, "main")
	mustGit(t, fixture.super, "submodule", "add", fixture.sub, "sub")
	gitenvtest.Git(t, fixture.super, "commit", "-q", "-m", "submodule")
	script := filepath.Join(t.TempDir(), "upload.sh")
	writeExecutable(t, script, "#!/bin/sh\necho fired >> '"+fixture.marker+"'\nexec git-upload-pack \"$@\"\n")
	for position := range clones {
		dir := filepath.Join(t.TempDir(), fmt.Sprintf("clone-%d", position))
		gitenvtest.Git(t, fixture.super, "clone", "-q", fixture.super, dir)
		mustGit(t, dir, "submodule", "update", "--init")
		gitenvtest.Git(t, filepath.Join(dir, "sub"), "config", "remote.origin.uploadpack", script)
		fixture.clones = append(fixture.clones, dir)
	}
	return fixture
}

func (fixture submoduleFixture) bumpSubmodule(t *testing.T) {
	t.Helper()
	advanceOrigin(t, fixture.sub, "sub-two")
	inner := filepath.Join(fixture.super, "sub")
	gitenvtest.Git(t, inner, "fetch", "-q", "origin")
	gitenvtest.Git(t, inner, "checkout", "-q", "origin/main")
	gitenvtest.Git(t, fixture.super, "add", "sub")
	gitenvtest.Git(t, fixture.super, "commit", "-q", "-m", "bump")
}

func mustGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	if out, err := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func TestPullDescendingIntoSubmodulesIsRefusedAndRunsNoTransport(t *testing.T) {
	for _, flag := range []string{"--recurse-submodules", "--recurse-submodules=on-demand", "--rec=on-demand"} {
		t.Run(flag, func(t *testing.T) {
			gitenvtest.IsolateConfig(t)
			fixture := newSubmoduleFixture(t, 2)
			fixture.bumpSubmodule(t)
			rawGit(t, fixture.clones[0], "pull", "--ff-only", flag)
			if !fired(fixture.marker) {
				t.Fatalf("control: raw git pull %s did not run the upload-pack of the submodule", flag)
			}
			removeMarker(t, fixture.marker)
			requireRefusal(t, gitenv.Command(t.Context(), "-C", fixture.clones[1], "pull", "--ff-only", flag), flag)
			if fired(fixture.marker) {
				t.Fatalf("git pull %s ran the upload-pack of the submodule", flag)
			}
		})
	}
}

func TestPullWithoutRecursionIntoSubmodulesRunsNoTransport(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	fixture := newSubmoduleFixture(t, 2)
	fixture.bumpSubmodule(t)
	rawGit(t, fixture.clones[0], "pull", "--ff-only")
	if !fired(fixture.marker) {
		t.Fatal("control: raw plain git pull did not descend into the submodule, the on-demand default must reach it")
	}
	removeMarker(t, fixture.marker)
	requireRefusal(t, gitenv.Command(t.Context(), "-C", fixture.clones[1], "pull", "--ff-only"), "remote.origin.uploadpack")
	if fired(fixture.marker) {
		t.Fatal("git pull descended into the submodule and ran its upload-pack")
	}
}

func TestPullWithTheFetchRecursionOfTheRepoRunsNoTransport(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	fixture := newSubmoduleFixture(t, 2)
	fixture.bumpSubmodule(t)
	for _, clone := range fixture.clones {
		gitenvtest.Git(t, clone, "config", "fetch.recurseSubmodules", "true")
	}
	rawGit(t, fixture.clones[0], "pull", "--ff-only")
	if !fired(fixture.marker) {
		t.Fatal("control: raw git pull with fetch.recurseSubmodules=true did not descend into the submodule")
	}
	removeMarker(t, fixture.marker)
	requireRefusal(t, gitenv.Command(t.Context(), "-C", fixture.clones[1], "pull", "--ff-only"), "remote.origin.uploadpack")
	if fired(fixture.marker) {
		t.Fatal("git pull descended into the submodule the repo sets to recurse by fetch.recurseSubmodules")
	}
}

func TestPullWithRecursionOffRunsNoTransport(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	fixture := newSubmoduleFixture(t, 1)
	fixture.bumpSubmodule(t)
	requireRefusal(t, gitenv.Command(t.Context(), "-C", fixture.clones[0], "pull", "--ff-only", "--recurse-submodules=no"), "remote.origin.uploadpack")
	if fired(fixture.marker) {
		t.Fatal("git pull --recurse-submodules=no ran the upload-pack of the submodule")
	}
}

func TestCheckoutOfTheRepoDoesNotRecurseIntoSubmodules(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	fixture := newSubmoduleFixture(t, 2)
	fixture.bumpSubmodule(t)
	smudge := filepath.Join(t.TempDir(), "smudge.sh")
	writeExecutable(t, smudge, "#!/bin/sh\necho fired >> '"+fixture.marker+"'\ncat\n")
	for _, clone := range fixture.clones {
		gitenvtest.Git(t, clone, "-c", "fetch.recurseSubmodules=false", "fetch", "-q", "origin")
		sub := filepath.Join(clone, "sub")
		gitenvtest.Git(t, sub, "config", "--unset", "remote.origin.uploadpack")
		gitenvtest.Git(t, sub, "fetch", "-q", "origin")
		gitenvtest.Git(t, sub, "config", "filter.trap.smudge", smudge)
		gitenvtest.Git(t, clone, "config", "submodule.recurse", "true")
	}
	rawGit(t, fixture.clones[0], "checkout", "-q", "origin/main")
	if !fired(fixture.marker) {
		t.Fatal("control: raw git checkout with submodule.recurse=true did not run the filter of the submodule")
	}
	removeMarker(t, fixture.marker)
	requireOutcome(t, gitenv.Command(t.Context(), "-C", fixture.clones[1], "checkout", "-q", "origin/main"), "")
	if fired(fixture.marker) {
		t.Fatal("git checkout recursed into the submodule of the repo and ran its filter")
	}
}

func TestStatusOfTheRepoDoesNotRunTheCleanFilterOfASubmoduleConfig(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	fixture := newSubmoduleFixture(t, 1)
	clone := fixture.clones[0]
	sub := filepath.Join(clone, "sub")
	gitenvtest.Git(t, sub, "config", "--unset", "remote.origin.uploadpack")
	clean := filepath.Join(t.TempDir(), "clean.sh")
	writeExecutable(t, clean, "#!/bin/sh\necho fired >> '"+fixture.marker+"'\ncat\n")
	gitenvtest.Git(t, sub, "config", "filter.trap.clean", clean)
	writeFixture(t, filepath.Join(sub, "f.txt"), "zzzzzzz\n")
	rawGit(t, clone, "status", "--porcelain")
	if !fired(fixture.marker) {
		t.Fatal("control: raw git status did not run the clean filter of the submodule config")
	}
	removeMarker(t, fixture.marker)
	requireOutcome(t, gitenv.Command(t.Context(), "-C", clone, "status", "--porcelain"), "")
	if fired(fixture.marker) {
		t.Fatal("git status of the repo ran the clean filter set in the config of a submodule")
	}
}

func TestStatusRefusesWhenASubmoduleSettingsCannotBeRead(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	fixture := newSubmoduleFixture(t, 1)
	writeFixture(t, filepath.Join(fixture.clones[0], "sub", ".git"), "gitdir: "+filepath.Join(t.TempDir(), "missing")+"\n")
	requireRefusal(t, gitenv.Command(t.Context(), "-C", fixture.clones[0], "status", "--porcelain"), "cannot read the command settings of the repository")
}

func TestStatusRefusesWhenASubmoduleCannotBeInspected(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	fixture := newSubmoduleFixture(t, 1)
	subDir := filepath.Join(fixture.clones[0], "sub")
	if err := os.Chmod(subDir, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(subDir, 0o755); err != nil {
			t.Error(err)
		}
	})
	if _, err := os.Stat(filepath.Join(subDir, ".git")); err == nil {
		t.Skip("file permissions are not enforced for this user")
	}
	requireRefusal(t, gitenv.Command(t.Context(), "-C", fixture.clones[0], "status", "--porcelain"), "cannot read the command settings of the repository")
}
