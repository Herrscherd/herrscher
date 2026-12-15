package gitenv_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestSubsectionContainingEqualsIsNeutralised(t *testing.T) {
	isolateGitConfig(t)
	repo := trackedRepoWithDirtyFile(t, "*.txt filter=t=rap\n")
	marker := filepath.Join(t.TempDir(), "fired")
	gitenvtest.Git(t, repo, "config", "filter.t=rap.clean", trapScript(t, marker))
	rawGit(t, repo, "status", "--porcelain")
	if !fired(marker) {
		t.Fatal("control: raw git did not run the filter whose subsection contains =")
	}
	removeMarker(t, marker)
	runHardened(t, repo, marker, []string{"status", "--porcelain"})
	runHardened(t, repo, marker, []string{"diff"})
}

func TestInheritedGitConfigEnvironmentDoesNotReachGit(t *testing.T) {
	isolateGitConfig(t)
	repo := gitenvtest.NewRepo(t, "main")
	t.Setenv("GIT_CONFIG_COUNT", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "filter.trap.clean")
	t.Setenv("GIT_CONFIG_VALUE_0", "/bin/false")
	if err := gitenv.Command(t.Context(), "-C", repo, "config", "--get", "filter.trap.clean").Run(); err == nil {
		t.Fatal("an inherited GIT_CONFIG_* entry reached git")
	}
	if out, err := gitenv.Command(t.Context(), "-C", repo, "status", "--porcelain").CombinedOutput(); err != nil {
		t.Fatalf("status failed with an inherited GIT_CONFIG_COUNT: %v\n%s", err, out)
	}
}

func TestCanonicalLFSRequiredStillFailsWithoutGitLFS(t *testing.T) {
	isolateGitConfig(t)
	repo := trackedRepoWithDirtyFile(t, "*.txt filter=lfs\n")
	gitenvtest.Git(t, repo, "config", "filter.lfs.clean", "git-lfs clean -- %f")
	gitenvtest.Git(t, repo, "config", "filter.lfs.smudge", "git-lfs smudge -- %f")
	gitenvtest.Git(t, repo, "config", "filter.lfs.process", "git-lfs filter-process")
	gitenvtest.Git(t, repo, "config", "filter.lfs.required", "true")
	t.Setenv("PATH", pathWithGitAndSh(t))
	out, err := gitenv.Command(t.Context(), "-C", repo, "status", "--porcelain").CombinedOutput()
	if err == nil {
		t.Fatal("status succeeded although filter.lfs.required=true and git-lfs is absent")
	}
	if !strings.Contains(string(out), "git-lfs") {
		t.Fatalf("status failed for another reason than the missing git-lfs: %v\n%s", err, out)
	}
}

func TestSigningProgramsOfTheRepoDoNotRun(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, repo, script string)
	}{
		{"gpg.program", func(t *testing.T, repo, script string) {
			t.Helper()
			gitenvtest.Git(t, repo, "config", "gpg.program", script)
			gitenvtest.Git(t, repo, "config", "commit.gpgsign", "true")
			gitenvtest.Git(t, repo, "config", "user.signingkey", "fixture")
		}},
		{"gpg.ssh.program", func(t *testing.T, repo, script string) {
			t.Helper()
			gitenvtest.Git(t, repo, "config", "gpg.format", "ssh")
			gitenvtest.Git(t, repo, "config", "gpg.ssh.program", script)
			gitenvtest.Git(t, repo, "config", "commit.gpgsign", "true")
			gitenvtest.Git(t, repo, "config", "user.signingkey", "fixture")
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			isolateGitConfig(t)
			repo := trackedRepoWithDirtyFile(t, "")
			marker := filepath.Join(t.TempDir(), "fired")
			tc.setup(t, repo, trapScript(t, marker))
			t.Setenv("PATH", pathWithGitAndSh(t))
			rawGit(t, repo, "commit", "-q", "-am", "three")
			if !fired(marker) {
				t.Fatal("control: raw git did not run the signing program")
			}
			removeMarker(t, marker)
			if err := gitenv.Command(t.Context(), "-C", repo, "commit", "-q", "-am", "three").Run(); err == nil {
				t.Fatal("a signed commit succeeded without a signing program")
			}
			if fired(marker) {
				t.Fatal("git commit ran the signing program the repo sets")
			}
		})
	}
}

func TestLogShowSignatureDoesNotRunTheDefaultVerifier(t *testing.T) {
	isolateGitConfig(t)
	repo := gitenvtest.NewRepo(t, "main")
	marker := filepath.Join(t.TempDir(), "fired")
	gitenvtest.Git(t, repo, "update-ref", "refs/heads/signed", commitWithSignatureHeader(t, repo))
	gitenvtest.Git(t, repo, "config", "log.showSignature", "true")
	t.Setenv("PATH", pathWithFakeGPG(t, marker))
	rawGit(t, repo, "log", "-1", "signed")
	if !fired(marker) {
		t.Fatal("control: raw git did not run the verifier of log.showSignature")
	}
	removeMarker(t, marker)
	runHardened(t, repo, marker, []string{"log", "-1", "signed"})
}

func TestLogPatchSwitchesOffTheExternalDiffOfTheRepo(t *testing.T) {
	isolateGitConfig(t)
	repo := trackedRepoWithDirtyFile(t, "")
	marker := filepath.Join(t.TempDir(), "fired")
	gitenvtest.Git(t, repo, "config", "diff.external", trapScript(t, marker))
	rawGit(t, repo, "log", "--ext-diff", "-p", "-1")
	if !fired(marker) {
		t.Fatal("control: raw git log --ext-diff did not run diff.external")
	}
	removeMarker(t, marker)
	cmd := gitenv.Command(t.Context(), "-C", repo, "log", "-p", "-1")
	if !slices.Contains(cmd.Args, "--no-ext-diff") {
		t.Fatalf("log -p is built without --no-ext-diff: %v", cmd.Args)
	}
	runHardened(t, repo, marker, []string{"log", "-p", "-1"})
}

func TestPatchVerbsAreBuiltWithNoTextconv(t *testing.T) {
	isolateGitConfig(t)
	repo := trackedRepoWithDirtyFile(t, "")
	for _, args := range [][]string{{"diff"}, {"show", "HEAD"}, {"log", "-p", "-1"}} {
		t.Run(args[0], func(t *testing.T) {
			cmd := gitenv.Command(t.Context(), append([]string{"-C", repo}, args...)...)
			if !slices.Contains(cmd.Args, "--no-textconv") {
				t.Fatalf("%s is built without --no-textconv: %v", args[0], cmd.Args)
			}
		})
	}
}

func rawGit(t *testing.T, repo string, args ...string) {
	t.Helper()
	if out, err := exec.CommandContext(t.Context(), "git", append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
		t.Logf("raw git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

func fired(marker string) bool {
	_, err := os.Stat(marker)
	return err == nil
}

func removeMarker(t *testing.T, marker string) {
	t.Helper()
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
}

func TestTagSigningProgramOfTheRepoDoesNotRun(t *testing.T) {
	isolateGitConfig(t)
	repo := trackedRepoWithDirtyFile(t, "")
	marker := filepath.Join(t.TempDir(), "fired")
	gitenvtest.Git(t, repo, "config", "gpg.program", trapScript(t, marker))
	gitenvtest.Git(t, repo, "config", "user.signingkey", "fixture")
	t.Setenv("PATH", pathWithGitAndSh(t))
	rawGit(t, repo, "tag", "-s", "-m", "signed", "v1")
	if !fired(marker) {
		t.Fatal("control: raw git tag -s did not run the signing program")
	}
	removeMarker(t, marker)
	if err := gitenv.Command(t.Context(), "-C", repo, "tag", "-s", "-m", "signed", "v2").Run(); err == nil {
		t.Fatal("a signed tag succeeded without a signing program")
	}
	if fired(marker) {
		t.Fatal("git tag ran the signing program the repo sets")
	}
}

func commitWithSignatureHeader(t *testing.T, repo string) string {
	t.Helper()
	tree := gitenvtest.Git(t, repo, "hash-object", "-t", "tree", "-w", os.DevNull)
	body := "tree " + tree + "\n" +
		"author fixture <fixture@example.invalid> 0 +0000\n" +
		"committer fixture <fixture@example.invalid> 0 +0000\n" +
		"gpgsig -----BEGIN PGP SIGNATURE-----\n \n iQ==\n -----END PGP SIGNATURE-----\n" +
		"\nsigned\n"
	path := filepath.Join(t.TempDir(), "commit.txt")
	writeFixture(t, path, body)
	return gitenvtest.Git(t, repo, "hash-object", "-t", "commit", "-w", path)
}

func pathWithGitAndSh(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, tool := range []string{"git", "sh"} {
		path, err := exec.LookPath(tool)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(path, filepath.Join(dir, tool)); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func pathWithFakeGPG(t *testing.T, marker string) string {
	t.Helper()
	dir := pathWithGitAndSh(t)
	gpg := filepath.Join(dir, "gpg")
	writeFixture(t, gpg, "#!/bin/sh\necho fired >> '"+marker+"'\nexit 1\n")
	if err := os.Chmod(gpg, 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}
