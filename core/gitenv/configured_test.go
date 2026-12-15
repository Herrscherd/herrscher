package gitenv_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestArchiveCannotRunTheSmudgeOfTheRepo(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	repo := trackedRepoWithDirtyFile(t, "*.txt filter=trap\n")
	marker := filepath.Join(t.TempDir(), "fired")
	gitenvtest.Git(t, repo, "config", "filter.trap.smudge", trapScript(t, marker))
	runHardened(t, repo, marker, []string{"archive", "HEAD"})
}

func TestBlameCannotRunTheTextconvOfTheRepo(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	repo := trackedRepoWithDirtyFile(t, "*.txt diff=trap\n")
	marker := filepath.Join(t.TempDir(), "fired")
	gitenvtest.Git(t, repo, "config", "diff.trap.textconv", trapScript(t, marker))
	runHardened(t, repo, marker, []string{"blame", "f.txt"})
}

func TestMergeCannotRunTheMergeDriverOfTheRepo(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	repo := gitenvtest.NewRepo(t, "main")
	writeFixture(t, filepath.Join(repo, ".gitattributes"), "*.txt merge=trap\n")
	writeFixture(t, filepath.Join(repo, "f.txt"), "a\nb\nc\n")
	gitenvtest.Git(t, repo, "add", ".")
	gitenvtest.Git(t, repo, "commit", "-q", "-m", "base")
	gitenvtest.Git(t, repo, "checkout", "-q", "-b", "side")
	writeFixture(t, filepath.Join(repo, "f.txt"), "a\nB1\nc\n")
	gitenvtest.Git(t, repo, "commit", "-q", "-am", "side")
	gitenvtest.Git(t, repo, "checkout", "-q", "main")
	writeFixture(t, filepath.Join(repo, "f.txt"), "a\nb\nC2\n")
	gitenvtest.Git(t, repo, "commit", "-q", "-am", "main")
	marker := filepath.Join(t.TempDir(), "fired")
	gitenvtest.Git(t, repo, "config", "merge.trap.driver", trapScript(t, marker))
	if err := gitenv.Command(t.Context(), "-C", repo, "merge", "--no-edit", "side").Run(); err != nil {
		t.Logf("merge stopped: %v", err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("git merge ran the merge driver the repo sets")
	}
}

func TestPullCannotRunTheSmudgeOfTheRepo(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	origin := gitenvtest.NewRepo(t, "main")
	writeFixture(t, filepath.Join(origin, "f.txt"), "one\n")
	gitenvtest.Git(t, origin, "add", ".")
	gitenvtest.Git(t, origin, "commit", "-q", "-m", "one")
	clone := filepath.Join(t.TempDir(), "clone")
	gitenvtest.Git(t, origin, "clone", "-q", origin, clone)
	writeFixture(t, filepath.Join(origin, ".gitattributes"), "*.txt filter=trap\n")
	writeFixture(t, filepath.Join(origin, "f.txt"), "two\n")
	gitenvtest.Git(t, origin, "add", ".")
	gitenvtest.Git(t, origin, "commit", "-q", "-m", "two")
	marker := filepath.Join(t.TempDir(), "fired")
	gitenvtest.Git(t, clone, "config", "filter.trap.smudge", trapScript(t, marker))
	runHardened(t, clone, marker, []string{"pull", "--ff-only"})
}

func TestLocalCleanDoesNotSwitchOffAGlobalSmudge(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	repo := trackedRepoWithDirtyFile(t, "*.txt filter=trap\n")
	localMarker := filepath.Join(t.TempDir(), "local")
	globalMarker := filepath.Join(t.TempDir(), "global")
	gitenvtest.Git(t, repo, "config", "filter.trap.clean", trapScript(t, localMarker))
	gitenvtest.IsolateGlobalConfig(t, "[filter \"trap\"]\n\tsmudge = "+trapScript(t, globalMarker)+"\n")
	if out, err := gitenv.Command(t.Context(), "-C", repo, "status", "--porcelain").CombinedOutput(); err != nil {
		t.Fatalf("git status: %v\n%s", err, out)
	}
	if _, err := os.Stat(localMarker); err == nil {
		t.Fatal("git status ran the local clean the repo sets")
	}
	if out, err := gitenv.Command(t.Context(), "-C", repo, "checkout", "--force", "HEAD").CombinedOutput(); err != nil {
		t.Fatalf("git checkout: %v\n%s", err, out)
	}
	if _, err := os.Stat(globalMarker); err != nil {
		t.Fatal("the global smudge did not run: a local clean must not switch off the global smudge of the same driver")
	}
}

func TestCanonicalLFSRunsTheGitLFSOfThePATH(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	bin := t.TempDir()
	trace := filepath.Join(t.TempDir(), "lfs.trace")
	writeExecutable(t, filepath.Join(bin, "git-lfs"), "#!/bin/sh\necho \"$1\" >> '"+trace+"'\ncat\n")
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	repo := trackedRepoWithDirtyFile(t, "*.txt filter=lfs\n")
	gitenvtest.Git(t, repo, "config", "filter.lfs.clean", "git-lfs clean -- %f")
	gitenvtest.Git(t, repo, "config", "filter.lfs.smudge", "git-lfs smudge -- %f")
	gitenvtest.Git(t, repo, "config", "filter.lfs.required", "true")
	for _, args := range [][]string{{"status", "--porcelain"}, {"checkout", "--force", "HEAD"}} {
		if out, err := gitenv.Command(t.Context(), append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
		}
	}
	got, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal("the canonical git-lfs configuration did not run git-lfs from the PATH")
	}
	if !strings.Contains(string(got), "clean") || !strings.Contains(string(got), "smudge") {
		t.Fatalf("git-lfs trace = %q, want clean and smudge", got)
	}
}

func TestNonCanonicalLFSNameDoesNotRunTheRepoCommand(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	repo := trackedRepoWithDirtyFile(t, "*.txt filter=lfs\n")
	marker := filepath.Join(t.TempDir(), "fired")
	gitenvtest.Git(t, repo, "config", "filter.lfs.smudge", trapScript(t, marker))
	runHardened(t, repo, marker, []string{"checkout", "--force", "HEAD"})
}

func writeExecutable(t *testing.T, path, content string) {
	t.Helper()
	writeFixture(t, path, content)
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestCommandIsNotStartedWhenTheRepositoryConfigCannotBeRead(t *testing.T) {
	gitenvtest.IsolateGlobalConfig(t, "[filter \"trap\"\n")
	cmd := gitenv.CommandIn(t.Context(), t.TempDir(), "status")
	if cmd.Err == nil {
		t.Fatal("a command whose repository config cannot be read was built without an error")
	}
	if err := cmd.Run(); err == nil {
		t.Fatal("Run succeeded for a command whose repository config cannot be read")
	}
	if cmd.Process != nil {
		t.Fatal("git was started although its repository config cannot be read")
	}
}
