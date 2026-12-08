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

func TestPullCannotRunTheUploadPackOfTheRepo(t *testing.T) {
	isolateGitConfig(t)
	origin, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	script := filepath.Join(t.TempDir(), "upload.sh")
	writeExecutable(t, script, "#!/bin/sh\necho fired >> '"+marker+"'\nexec git-upload-pack \"$@\"\n")
	gitenvtest.Git(t, clone, "config", "remote.origin.uploadpack", script)
	advanceOrigin(t, origin, "two")
	rawGit(t, clone, "pull", "--ff-only")
	if !fired(marker) {
		t.Fatal("control: raw git pull did not run the upload-pack of the repo")
	}
	removeMarker(t, marker)
	advanceOrigin(t, origin, "tre")
	runHardened(t, clone, marker, []string{"pull", "--ff-only"})
}

func TestPullCannotRunTheVcsHelperOfTheRepo(t *testing.T) {
	isolateGitConfig(t)
	origin, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	helpers := t.TempDir()
	writeExecutable(t, filepath.Join(helpers, "git-remote-trap"), "#!/bin/sh\necho fired >> '"+marker+"'\nexit 1\n")
	t.Setenv("PATH", helpers+string(os.PathListSeparator)+os.Getenv("PATH"))
	gitenvtest.Git(t, clone, "config", "remote.origin.vcs", "trap")
	advanceOrigin(t, origin, "two")
	rawGit(t, clone, "pull", "--ff-only")
	if !fired(marker) {
		t.Fatal("control: raw git pull did not run the vcs helper of the repo")
	}
	removeMarker(t, marker)
	advanceOrigin(t, origin, "tre")
	pullFastForward(t, clone)
	if fired(marker) {
		t.Fatal("git pull ran the vcs helper the repo sets")
	}
}

func TestPullCannotOpenTheExtTransportOfTheRepo(t *testing.T) {
	isolateGitConfig(t)
	_, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	script := filepath.Join(t.TempDir(), "ext.sh")
	writeExecutable(t, script, "#!/bin/sh\necho fired >> '"+marker+"'\nexit 1\n")
	gitenvtest.Git(t, clone, "config", "protocol.ext.allow", "always")
	gitenvtest.Git(t, clone, "config", "remote.origin.url", "ext::"+script)
	rawGit(t, clone, "pull", "--ff-only")
	if !fired(marker) {
		t.Fatal("control: raw git pull did not open the ext transport of the repo")
	}
	removeMarker(t, marker)
	pullFastForward(t, clone)
	if fired(marker) {
		t.Fatal("git pull opened the ext transport the repo sets")
	}
}

func TestPullCannotOpenTheExtTransportThroughInsteadOf(t *testing.T) {
	isolateGitConfig(t)
	_, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	script := filepath.Join(t.TempDir(), "ext.sh")
	writeExecutable(t, script, "#!/bin/sh\necho fired >> '"+marker+"'\nexit 1\n")
	gitenvtest.Git(t, clone, "config", "protocol.ext.allow", "always")
	gitenvtest.Git(t, clone, "config", "remote.origin.url", "alias:repo")
	gitenvtest.Git(t, clone, "config", "url.ext::"+script+" .insteadOf", "alias:")
	rawGit(t, clone, "pull", "--ff-only")
	if !fired(marker) {
		t.Fatal("control: raw git pull did not open the ext transport through insteadOf")
	}
	removeMarker(t, marker)
	pullFastForward(t, clone)
	if fired(marker) {
		t.Fatal("git pull opened the ext transport the repo reaches through insteadOf")
	}
}

func TestPullUsesTheSshCommandOfTheGlobalConfigNotTheRepoOne(t *testing.T) {
	isolateGitConfig(t)
	_, clone := originAndClone(t)
	globalMarker := filepath.Join(t.TempDir(), "global")
	localMarker := filepath.Join(t.TempDir(), "local")
	globalScript := filepath.Join(t.TempDir(), "global-ssh.sh")
	localScript := filepath.Join(t.TempDir(), "local-ssh.sh")
	writeExecutable(t, globalScript, "#!/bin/sh\necho global >> '"+globalMarker+"'\nexit 1\n")
	writeExecutable(t, localScript, "#!/bin/sh\necho local >> '"+localMarker+"'\nexit 1\n")
	t.Setenv("GIT_CONFIG_GLOBAL", writeGlobalConfig(t, "[core]\n\tsshCommand = "+globalScript+"\n"))
	gitenvtest.Git(t, clone, "config", "core.sshCommand", localScript)
	gitenvtest.Git(t, clone, "config", "remote.origin.url", "fake-host:repo.git")
	rawGit(t, clone, "pull", "--ff-only")
	if !fired(localMarker) {
		t.Fatal("control: raw git pull did not run the ssh command of the repo")
	}
	removeMarker(t, localMarker)
	pullFastForward(t, clone)
	if fired(localMarker) {
		t.Fatal("git pull ran the ssh command the repo sets")
	}
	if !fired(globalMarker) {
		t.Fatal("the ssh command of the global configuration did not run: the repo value must be replaced by it, not dropped")
	}
}

func TestCredentialHelperOfTheGlobalConfigIsKeptAndTheRepoOneIgnored(t *testing.T) {
	isolateGitConfig(t)
	repo := gitenvtest.NewRepo(t, "main")
	globalMarker := filepath.Join(t.TempDir(), "global")
	localMarker := filepath.Join(t.TempDir(), "local")
	globalScript := filepath.Join(t.TempDir(), "global-helper.sh")
	localScript := filepath.Join(t.TempDir(), "local-helper.sh")
	writeExecutable(t, globalScript, "#!/bin/sh\necho global >> '"+globalMarker+"'\n")
	writeExecutable(t, localScript, "#!/bin/sh\necho local >> '"+localMarker+"'\n")
	t.Setenv("GIT_CONFIG_GLOBAL", writeGlobalConfig(t, "[credential]\n\thelper = "+globalScript+"\n"))
	t.Setenv("GIT_TERMINAL_PROMPT", "0")
	gitenvtest.Git(t, repo, "config", "credential.helper", localScript)
	fill := func(cmd *exec.Cmd) {
		cmd.Stdin = strings.NewReader("protocol=https\nhost=example.invalid\n\n")
		if err := cmd.Run(); err != nil {
			t.Logf("credential fill: %v", err)
		}
	}
	fill(exec.CommandContext(t.Context(), "git", "-C", repo, "credential", "fill"))
	if !fired(localMarker) {
		t.Fatal("control: raw git credential fill did not run the helper of the repo")
	}
	removeMarker(t, localMarker)
	removeMarker(t, globalMarker)
	fill(gitenv.Command(t.Context(), "-C", repo, "credential", "fill"))
	if fired(localMarker) {
		t.Fatal("git credential fill ran the helper the repo sets")
	}
	if !fired(globalMarker) {
		t.Fatal("the credential helper of the global configuration did not run: it must be kept")
	}
}

func TestFsmonitorOfTheGlobalConfigDoesNotRun(t *testing.T) {
	isolateGitConfig(t)
	repo := trackedRepoWithDirtyFile(t, "")
	marker := filepath.Join(t.TempDir(), "fired")
	t.Setenv("GIT_CONFIG_GLOBAL", writeGlobalConfig(t, "[core]\n\tfsmonitor = "+trapScript(t, marker)+"\n"))
	rawGit(t, repo, "status", "--porcelain")
	if !fired(marker) {
		t.Fatal("control: raw git status did not run the global fsmonitor")
	}
	removeMarker(t, marker)
	if err := gitenv.Command(t.Context(), "-C", repo, "status", "--porcelain").Run(); err != nil {
		t.Fatalf("git status: %v", err)
	}
	if fired(marker) {
		t.Fatal("git status ran the fsmonitor of the global configuration")
	}
}

func originAndClone(t *testing.T) (string, string) {
	t.Helper()
	origin := gitenvtest.NewRepo(t, "main")
	advanceOrigin(t, origin, "one")
	clone := filepath.Join(t.TempDir(), "clone")
	gitenvtest.Git(t, origin, "clone", "-q", origin, clone)
	return origin, clone
}

func advanceOrigin(t *testing.T, origin, content string) {
	t.Helper()
	writeFixture(t, filepath.Join(origin, "f.txt"), content+"\n")
	gitenvtest.Git(t, origin, "add", ".")
	gitenvtest.Git(t, origin, "commit", "-q", "-m", content)
}

func writeGlobalConfig(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "global.cfg")
	writeFixture(t, path, content)
	return path
}

func pullFastForward(t *testing.T, clone string) {
	t.Helper()
	if err := gitenv.Command(t.Context(), "-C", clone, "pull", "--ff-only").Run(); err != nil {
		t.Logf("pull: %v", err)
	}
}
