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

func TestPullRefusesALocalUploadPackOfTheRepo(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, origin, clone, script string)
		pull  []string
		key   string
	}{
		{
			name: "origin",
			setup: func(t *testing.T, _, clone, script string) {
				t.Helper()
				gitenvtest.Git(t, clone, "config", "remote.origin.uploadpack", script)
			},
			pull: []string{"pull", "--ff-only"},
			key:  "remote.origin.uploadpack",
		},
		{
			name: "another remote, with a tag main and the branch pointing at it",
			setup: func(t *testing.T, origin, clone, script string) {
				t.Helper()
				gitenvtest.Git(t, clone, "remote", "add", "other", origin)
				gitenvtest.Git(t, origin, "tag", "main")
				gitenvtest.Git(t, clone, "config", "branch.main.remote", "other")
				gitenvtest.Git(t, clone, "config", "branch.main.merge", "refs/heads/main")
				gitenvtest.Git(t, clone, "config", "remote.other.uploadpack", script)
			},
			pull: []string{"pull", "--ff-only"},
			key:  "remote.other.uploadpack",
		},
		{
			name: "pull --all, which fetch forwards to every remote",
			setup: func(t *testing.T, _, clone, script string) {
				t.Helper()
				gitenvtest.Git(t, clone, "config", "remote.origin.uploadpack", script)
			},
			pull: []string{"pull", "--all"},
			key:  "remote.origin.uploadpack",
		},
		{
			name: "a positional remote after -j",
			setup: func(t *testing.T, origin, clone, script string) {
				t.Helper()
				gitenvtest.Git(t, clone, "remote", "add", "other", origin)
				gitenvtest.Git(t, clone, "config", "remote.other.uploadpack", script)
			},
			pull: []string{"pull", "-j", "2", "--ff-only", "other", "main"},
			key:  "remote.other.uploadpack",
		},
		{
			name: "a positional remote behind bundled short flags",
			setup: func(t *testing.T, origin, clone, script string) {
				t.Helper()
				gitenvtest.Git(t, clone, "remote", "add", "other", origin)
				gitenvtest.Git(t, clone, "config", "remote.other.uploadpack", script)
			},
			pull: []string{"pull", "-qv", "--ff-only", "other", "main"},
			key:  "remote.other.uploadpack",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gitenvtest.IsolateConfig(t)
			origin, clone := originAndClone(t)
			marker := filepath.Join(t.TempDir(), "fired")
			script := filepath.Join(t.TempDir(), "upload.sh")
			writeExecutable(t, script, "#!/bin/sh\necho fired >> '"+marker+"'\nexec git-upload-pack \"$@\"\n")
			tc.setup(t, origin, clone, script)
			advanceOrigin(t, origin, "two")
			rawGit(t, clone, tc.pull...)
			if !fired(marker) {
				t.Fatal("control: raw git pull did not run the upload-pack of the repo")
			}
			removeMarker(t, marker)
			advanceOrigin(t, origin, "tre")
			requireRefusal(t, gitenv.Command(t.Context(), append([]string{"-C", clone}, tc.pull...)...), tc.key)
			if fired(marker) {
				t.Fatal("git pull ran the upload-pack the repo sets")
			}
		})
	}
}

func TestPartialCloneLazyFetchOfTheRepoRunsNoUploadPack(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	origin := gitenvtest.NewRepo(t, "main")
	advanceOrigin(t, origin, "one")
	advanceOrigin(t, origin, "two")
	gitenvtest.Git(t, origin, "config", "uploadpack.allowFilter", "true")
	marker := filepath.Join(t.TempDir(), "fired")
	script := filepath.Join(t.TempDir(), "upload.sh")
	writeExecutable(t, script, "#!/bin/sh\necho fired >> '"+marker+"'\nexec git-upload-pack \"$@\"\n")
	partialClone := func() string {
		dir := filepath.Join(t.TempDir(), "clone")
		gitenvtest.Git(t, origin, "clone", "-q", "--filter=blob:none", "--no-checkout", "file://"+origin, dir)
		gitenvtest.Git(t, dir, "config", "remote.origin.uploadpack", script)
		return dir
	}
	rawGit(t, partialClone(), "show", "HEAD:f.txt")
	if !fired(marker) {
		t.Fatal("control: raw git show did not lazy-fetch through the upload-pack of the repo")
	}
	removeMarker(t, marker)
	clone := partialClone()
	requireRefusal(t, gitenv.Command(t.Context(), "-C", clone, "show", "HEAD:f.txt"), "remote.origin.uploadpack")
	requireRefusal(t, gitenv.Command(t.Context(), "-C", clone, "diff", "HEAD~1", "HEAD"), "remote.origin.uploadpack")
	if fired(marker) {
		t.Fatal("git lazy-fetched through the upload-pack the repo sets")
	}
}

func TestPullUsesTheUploadPackOfTheGlobalConfigOfThePulledRemote(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	origin, clone := originAndClone(t)
	gitenvtest.Git(t, clone, "remote", "add", "other", origin)
	globalMarker := filepath.Join(t.TempDir(), "global")
	globalScript := filepath.Join(t.TempDir(), "global-upload.sh")
	writeExecutable(t, globalScript, "#!/bin/sh\necho global >> '"+globalMarker+"'\nexec git-upload-pack \"$@\"\n")
	t.Setenv("GIT_CONFIG_GLOBAL", writeGlobalConfig(t, "[remote \"other\"]\n\tuploadpack = "+globalScript+"\n"))
	advanceOrigin(t, origin, "two")
	requireOutcome(t, gitenv.Command(t.Context(), "-C", clone, "pull", "--ff-only", "other", "main"), "")
	if !fired(globalMarker) {
		t.Fatal("the upload-pack of the global configuration for the pulled remote did not run: it must be kept")
	}
}

func TestPullCannotRunTheVcsHelperOfTheRepo(t *testing.T) {
	gitenvtest.IsolateConfig(t)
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
	requireOutcome(t, gitenv.Command(t.Context(), "-C", clone, "pull", "--ff-only"), "transport '' not allowed")
	if fired(marker) {
		t.Fatal("git pull ran the vcs helper the repo sets")
	}
}

func TestPullCannotOpenTheExtTransportOfTheRepo(t *testing.T) {
	gitenvtest.IsolateConfig(t)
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
	requireOutcome(t, gitenv.Command(t.Context(), "-C", clone, "pull", "--ff-only"), "transport 'ext' not allowed")
	if fired(marker) {
		t.Fatal("git pull opened the ext transport the repo sets")
	}
}

func TestPullCannotOpenTheExtTransportThroughInsteadOf(t *testing.T) {
	gitenvtest.IsolateConfig(t)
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
	requireOutcome(t, gitenv.Command(t.Context(), "-C", clone, "pull", "--ff-only"), "transport 'ext' not allowed")
	if fired(marker) {
		t.Fatal("git pull opened the ext transport the repo reaches through insteadOf")
	}
}

func TestPullUsesTheSSHCommandOfTheGlobalConfigNotTheRepoOne(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	unsetEnv(t, "GIT_SSH_COMMAND")
	unsetEnv(t, "GIT_SSH")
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
	requireOutcome(t, gitenv.Command(t.Context(), "-C", clone, "pull", "--ff-only"), "Could not read from remote repository")
	if fired(localMarker) {
		t.Fatal("git pull ran the ssh command the repo sets")
	}
	if !fired(globalMarker) {
		t.Fatal("the ssh command of the global configuration did not run: the repo value must be replaced by it, not dropped")
	}
}

func TestPullKeepsTheGitSSHOfTheOperator(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	unsetEnv(t, "GIT_SSH_COMMAND")
	_, clone := originAndClone(t)
	operatorMarker := filepath.Join(t.TempDir(), "operator")
	repoMarker := filepath.Join(t.TempDir(), "repo")
	operatorDir := filepath.Join(t.TempDir(), "with space")
	if err := os.Mkdir(operatorDir, 0o755); err != nil {
		t.Fatal(err)
	}
	operatorSSH := filepath.Join(operatorDir, "operator ssh.sh")
	repoSSH := filepath.Join(t.TempDir(), "repo-ssh.sh")
	writeExecutable(t, operatorSSH, "#!/bin/sh\necho operator >> '"+operatorMarker+"'\nexit 1\n")
	writeExecutable(t, repoSSH, "#!/bin/sh\necho repo >> '"+repoMarker+"'\nexit 1\n")
	t.Setenv("GIT_SSH", operatorSSH)
	gitenvtest.Git(t, clone, "config", "core.sshCommand", repoSSH)
	gitenvtest.Git(t, clone, "config", "remote.origin.url", "fake-host:repo.git")
	rawGit(t, clone, "pull", "--ff-only")
	if !fired(repoMarker) {
		t.Fatal("control: raw git pull did not run the ssh command of the repo")
	}
	removeMarker(t, repoMarker)
	requireOutcome(t, gitenv.Command(t.Context(), "-C", clone, "pull", "--ff-only"), "Could not read from remote repository")
	if fired(repoMarker) {
		t.Fatal("git pull ran the ssh command the repo sets")
	}
	if !fired(operatorMarker) {
		t.Fatal("the GIT_SSH of the operator did not run: it must replace the default ssh, not be overwritten by it")
	}
}

func TestSubmoduleUpdateCommandOfTheRepoDoesNotRun(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	t.Setenv("GIT_CONFIG_GLOBAL", writeGlobalConfig(t, "[protocol \"file\"]\n\tallow = always\n"))
	sub := gitenvtest.NewRepo(t, "main")
	advanceOrigin(t, sub, "sub")
	super := gitenvtest.NewRepo(t, "main")
	mustGit(t, super, "submodule", "add", sub, "sub")
	gitenvtest.Git(t, super, "commit", "-q", "-m", "submodule")
	marker := filepath.Join(t.TempDir(), "fired")
	script := filepath.Join(t.TempDir(), "update.sh")
	writeExecutable(t, script, "#!/bin/sh\necho fired >> '"+marker+"'\n")
	cloneWithUpdateCommand := func() string {
		dir := filepath.Join(t.TempDir(), "clone")
		gitenvtest.Git(t, super, "clone", "-q", super, dir)
		gitenvtest.Git(t, dir, "config", "submodule.sub.update", "!"+script)
		return dir
	}
	rawGit(t, cloneWithUpdateCommand(), "submodule", "update", "--init")
	if !fired(marker) {
		t.Fatal("control: raw git submodule update did not run the update command of the repo")
	}
	removeMarker(t, marker)
	requireRefusal(t, gitenv.Command(t.Context(), "-C", cloneWithUpdateCommand(), "submodule", "update", "--init"), "is not a command herrscher allows")
	if fired(marker) {
		t.Fatal("git submodule update ran the update command the repo sets")
	}
}

func TestCredentialHelperOfTheGlobalConfigIsKeptAndTheRepoOneIgnored(t *testing.T) {
	gitenvtest.IsolateConfig(t)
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
	fill := func(cmd *exec.Cmd) *exec.Cmd {
		cmd.Stdin = strings.NewReader("protocol=https\nhost=example.invalid\n\n")
		return cmd
	}
	requireOutcome(t, fill(exec.CommandContext(t.Context(), "git", "-C", repo, "credential", "fill")), "terminal prompts disabled")
	if !fired(localMarker) {
		t.Fatal("control: raw git credential fill did not run the helper of the repo")
	}
	removeMarker(t, localMarker)
	removeMarker(t, globalMarker)
	requireOutcome(t, fill(gitenv.Command(t.Context(), "-C", repo, "credential", "fill")), "terminal prompts disabled")
	if fired(localMarker) {
		t.Fatal("git credential fill ran the helper the repo sets")
	}
	if !fired(globalMarker) {
		t.Fatal("the credential helper of the global configuration did not run: it must be kept")
	}
}

func TestFsmonitorOfTheGlobalConfigDoesNotRun(t *testing.T) {
	gitenvtest.IsolateConfig(t)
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

func unsetEnv(t *testing.T, name string) {
	t.Helper()
	t.Setenv(name, "")
	if err := os.Unsetenv(name); err != nil {
		t.Fatal(err)
	}
}

func requireRefusal(t *testing.T, cmd *exec.Cmd, key string) {
	t.Helper()
	err := cmd.Run()
	if err == nil {
		t.Fatalf("%v succeeded, want a refusal naming %s", cmd.Args, key)
	}
	if !strings.Contains(err.Error(), key) {
		t.Fatalf("%v failed with %v, want a refusal naming %s", cmd.Args, err, key)
	}
}

func requireOutcome(t *testing.T, cmd *exec.Cmd, want string) {
	t.Helper()
	out, err := cmd.CombinedOutput()
	if want == "" {
		if err != nil {
			t.Fatalf("%v: %v\n%s", cmd.Args, err, out)
		}
		return
	}
	if err == nil {
		t.Fatalf("%v succeeded, want a failure with %q\n%s", cmd.Args, want, out)
	}
	if !strings.Contains(string(out), want) {
		t.Fatalf("%v failed with %v, want %q in the output\n%s", cmd.Args, err, want, out)
	}
}
