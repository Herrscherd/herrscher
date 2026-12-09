package gitenv_test

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

func TestFetchRefusesTheUploadPackOfTheRepo(t *testing.T) {
	isolateGitConfig(t)
	origin, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	gitenvtest.Git(t, clone, "config", "remote.origin.uploadpack", firingScript(t, marker))
	advanceOrigin(t, origin, "two")
	requireRefused(t, clone, marker, "remote.origin.uploadpack", "fetch", "origin")
}

func TestFetchUsesTheUploadPackOfTheGlobalConfig(t *testing.T) {
	isolateGitConfig(t)
	origin, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	t.Setenv("GIT_CONFIG_GLOBAL", writeGlobalConfig(t, "[remote \"origin\"]\n\tuploadpack = "+firingScript(t, marker)+"\n"))
	advanceOrigin(t, origin, "two")
	requireRunsThroughGitenv(t, clone, marker, "fetch", "origin")
}

func TestPushRefusesTheReceivePackOfTheRepo(t *testing.T) {
	isolateGitConfig(t)
	_, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	gitenvtest.Git(t, clone, "config", "remote.origin.receivepack", firingScript(t, marker))
	commitInClone(t, clone)
	requireRefused(t, clone, marker, "remote.origin.receivepack", "push", "origin", "HEAD:refs/heads/topic")
}

func TestPushUsesTheReceivePackOfTheGlobalConfig(t *testing.T) {
	isolateGitConfig(t)
	_, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	t.Setenv("GIT_CONFIG_GLOBAL", writeGlobalConfig(t, "[remote \"origin\"]\n\treceivepack = "+firingScript(t, marker)+"\n"))
	commitInClone(t, clone)
	requireRunsThroughGitenv(t, clone, marker, "push", "origin", "HEAD:refs/heads/topic")
}

func TestLsRemoteRefusesTheUploadPackOfTheRepo(t *testing.T) {
	isolateGitConfig(t)
	_, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	gitenvtest.Git(t, clone, "config", "remote.origin.uploadpack", firingScript(t, marker))
	requireRefused(t, clone, marker, "remote.origin.uploadpack", "ls-remote", "origin")
}

func TestFetchCannotRunTheVcsHelperOfTheRepo(t *testing.T) {
	isolateGitConfig(t)
	origin, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	prependPath(t, helperNamed(t, "git-remote-trap", marker))
	gitenvtest.Git(t, clone, "config", "remote.origin.vcs", "trap")
	advanceOrigin(t, origin, "two")
	requireSilenced(t, clone, marker, "fetch", "origin")
}

func TestFetchCannotRunTheSSHCommandOfTheRepo(t *testing.T) {
	isolateGitConfig(t)
	origin, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	prependPath(t, helperNamed(t, "ssh", ""))
	gitenvtest.Git(t, clone, "config", "core.sshCommand", firingScript(t, marker))
	gitenvtest.Git(t, clone, "remote", "set-url", "origin", "127.0.0.1:"+origin)
	requireSilenced(t, clone, marker, "fetch", "origin")
}

func TestFetchUsesTheSSHCommandOfTheGlobalConfig(t *testing.T) {
	isolateGitConfig(t)
	origin, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	prependPath(t, helperNamed(t, "ssh", ""))
	t.Setenv("GIT_CONFIG_GLOBAL", writeGlobalConfig(t, "[core]\n\tsshCommand = "+firingScript(t, marker)+"\n"))
	gitenvtest.Git(t, clone, "remote", "set-url", "origin", "127.0.0.1:"+origin)
	requireRunsThroughGitenv(t, clone, marker, "fetch", "origin")
}

func TestFetchRefusesTheGitProxyOfTheRepo(t *testing.T) {
	isolateGitConfig(t)
	origin, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	gitenvtest.Git(t, clone, "remote", "set-url", "origin", "git://127.0.0.1"+origin)
	gitenvtest.Git(t, clone, "config", "core.gitProxy", firingScript(t, marker))
	requireRefused(t, clone, marker, "core.gitproxy", "fetch", "origin")
}

func TestFetchCannotRunTheCredentialHelperOfTheRepo(t *testing.T) {
	isolateGitConfig(t)
	t.Setenv("GIT_TERMINAL_PROMPT", "0")
	marker := filepath.Join(t.TempDir(), "fired")
	_, clone := originAndClone(t)
	gitenvtest.Git(t, clone, "config", "credential.helper", firingScript(t, marker))
	gitenvtest.Git(t, clone, "remote", "set-url", "origin", unauthorisedServer(t).URL+"/repo.git")
	requireSilenced(t, clone, marker, "fetch", "origin")
}

func TestFetchUsesTheCredentialHelperOfTheGlobalConfig(t *testing.T) {
	isolateGitConfig(t)
	t.Setenv("GIT_TERMINAL_PROMPT", "0")
	marker := filepath.Join(t.TempDir(), "fired")
	_, clone := originAndClone(t)
	t.Setenv("GIT_CONFIG_GLOBAL", writeGlobalConfig(t, "[credential]\n\thelper = "+firingScript(t, marker)+"\n"))
	gitenvtest.Git(t, clone, "remote", "set-url", "origin", unauthorisedServer(t).URL+"/repo.git")
	requireRunsThroughGitenv(t, clone, marker, "fetch", "origin")
}

func TestFetchCannotRunTheAskPassOfTheRepo(t *testing.T) {
	isolateGitConfig(t)
	t.Setenv("GIT_TERMINAL_PROMPT", "0")
	marker := filepath.Join(t.TempDir(), "fired")
	_, clone := originAndClone(t)
	gitenvtest.Git(t, clone, "config", "core.askPass", firingScript(t, marker))
	gitenvtest.Git(t, clone, "remote", "set-url", "origin", unauthorisedServer(t).URL+"/repo.git")
	requireSilenced(t, clone, marker, "fetch", "origin")
}

func TestFetchCannotOpenTheExtTransportOfTheRepo(t *testing.T) {
	isolateGitConfig(t)
	_, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	gitenvtest.Git(t, clone, "config", "protocol.ext.allow", "always")
	gitenvtest.Git(t, clone, "remote", "set-url", "origin", "ext::"+firingScript(t, marker))
	requireSilenced(t, clone, marker, "fetch", "origin")
}

func TestFetchCannotOpenTheExtTransportThroughInsteadOf(t *testing.T) {
	isolateGitConfig(t)
	_, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	gitenvtest.Git(t, clone, "config", "protocol.ext.allow", "always")
	gitenvtest.Git(t, clone, "config", "url.ext::"+firingScript(t, marker)+".insteadOf", "alias")
	gitenvtest.Git(t, clone, "remote", "set-url", "origin", "alias")
	requireSilenced(t, clone, marker, "fetch", "origin")
}

func TestPushCannotRunThePrePushHookOfTheRepo(t *testing.T) {
	isolateGitConfig(t)
	_, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	gitenvtest.Git(t, clone, "config", "core.hooksPath", hooksWithPrePush(t, marker))
	commitInClone(t, clone)
	requireSilenced(t, clone, marker, "push", "origin", "HEAD:refs/heads/topic")
}

func TestPushUsesTheHooksPathOfTheGlobalConfig(t *testing.T) {
	isolateGitConfig(t)
	_, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	t.Setenv("GIT_CONFIG_GLOBAL", writeGlobalConfig(t, "[core]\n\thooksPath = "+hooksWithPrePush(t, marker)+"\n"))
	commitInClone(t, clone)
	requireRunsThroughGitenv(t, clone, marker, "push", "origin", "HEAD:refs/heads/topic")
}

func TestPushDisablesRecursionIntoSubmodulesOfTheRepo(t *testing.T) {
	isolateGitConfig(t)
	_, clone := originAndClone(t)
	gitenvtest.Git(t, clone, "config", "push.recurseSubmodules", "on-demand")
	cmd := gitenv.CommandIn(t.Context(), clone, "push", "origin", "HEAD:refs/heads/topic")
	out, err := envCommandOutput(t, cmd.Env, clone, "config", "--get", "push.recurseSubmodules")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out) != "false" {
		t.Fatalf("push.recurseSubmodules under gitenv is %q, want false", out)
	}
}

func TestPushRefusesTheRecurseSubmodulesOption(t *testing.T) {
	isolateGitConfig(t)
	_, clone := originAndClone(t)
	requireRefusal(t, gitenv.Command(t.Context(), "-C", clone, "push", "--recurse-submodules=on-demand", "origin", "HEAD:refs/heads/topic"), "recurse-submodules")
}

func TestRevParseOfAPartialCloneDoesNotLazyFetchThroughTheUploadPackOfTheRepo(t *testing.T) {
	isolateGitConfig(t)
	origin := gitenvtest.NewRepo(t, "main")
	advanceOrigin(t, origin, "one")
	gitenvtest.Git(t, origin, "config", "uploadpack.allowFilter", "true")
	clone := filepath.Join(t.TempDir(), "partial")
	gitenvtest.Git(t, filepath.Dir(clone), "clone", "-q", "--no-checkout", "--filter=tree:0", "file://"+origin, clone)
	marker := filepath.Join(t.TempDir(), "fired")
	gitenvtest.Git(t, clone, "config", "remote.origin.uploadpack", firingScript(t, marker))
	requireSilenced(t, clone, marker, "rev-parse", "HEAD:f.txt")
}

func TestPairsAppendedToAHardenedCommandKeepItsHardening(t *testing.T) {
	isolateGitConfig(t)
	_, clone := originAndClone(t)
	cmd := gitenv.CommandIn(t.Context(), clone, "config", "--get", "x.probe")
	gitenv.Extend(cmd, []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=x.probe", "GIT_CONFIG_VALUE_0=hello"})
	out, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(string(out)) != "hello" {
		t.Fatalf("caller pair lost: got %q", out)
	}
	fsmonitor, err := envCommandOutput(t, cmd.Env, clone, "config", "--get", "core.fsmonitor")
	if err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(fsmonitor) != "false" {
		t.Fatalf("hardening lost: core.fsmonitor is %q, want false", fsmonitor)
	}
}

func requireSilenced(t *testing.T, repo, marker string, args ...string) {
	t.Helper()
	rawGit(t, repo, args...)
	if !fired(marker) {
		t.Fatalf("control: raw git %s did not run the program the repo sets", strings.Join(args, " "))
	}
	removeMarker(t, marker)
	if err := gitenv.Command(t.Context(), append([]string{"-C", repo}, args...)...).Run(); err != nil {
		t.Logf("git %s: %v", strings.Join(args, " "), err)
	}
	if fired(marker) {
		t.Fatalf("git %s ran the program the repo sets", strings.Join(args, " "))
	}
}

func requireRefused(t *testing.T, repo, marker, key string, args ...string) {
	t.Helper()
	rawGit(t, repo, args...)
	if !fired(marker) {
		t.Fatalf("control: raw git %s did not run the program the repo sets", strings.Join(args, " "))
	}
	removeMarker(t, marker)
	requireRefusal(t, gitenv.Command(t.Context(), append([]string{"-C", repo}, args...)...), key)
	if fired(marker) {
		t.Fatalf("git %s ran the program the repo sets", strings.Join(args, " "))
	}
}

func requireRunsThroughGitenv(t *testing.T, repo, marker string, args ...string) {
	t.Helper()
	if err := gitenv.Command(t.Context(), append([]string{"-C", repo}, args...)...).Run(); err != nil {
		t.Logf("git %s: %v", strings.Join(args, " "), err)
	}
	if !fired(marker) {
		t.Fatalf("git %s did not run the program of the global configuration: it must be kept", strings.Join(args, " "))
	}
}

func firingScript(t *testing.T, marker string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fire.sh")
	writeExecutable(t, path, "#!/bin/sh\necho fired >> '"+marker+"'\nexit 1\n")
	return path
}

func helperNamed(t *testing.T, name, marker string) string {
	t.Helper()
	dir := t.TempDir()
	body := "#!/bin/sh\nexit 255\n"
	if marker != "" {
		body = "#!/bin/sh\necho fired >> '" + marker + "'\nexit 1\n"
	}
	writeExecutable(t, filepath.Join(dir, name), body)
	return dir
}

func prependPath(t *testing.T, dir string) {
	t.Helper()
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func hooksWithPrePush(t *testing.T, marker string) string {
	t.Helper()
	dir := t.TempDir()
	writeExecutable(t, filepath.Join(dir, "pre-push"), "#!/bin/sh\necho fired >> '"+marker+"'\nexit 0\n")
	return dir
}

func unauthorisedServer(t *testing.T) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("WWW-Authenticate", `Basic realm="herrscher"`)
		writer.WriteHeader(http.StatusUnauthorized)
	}))
	t.Cleanup(server.Close)
	return server
}

func commitInClone(t *testing.T, clone string) {
	t.Helper()
	writeFixture(t, filepath.Join(clone, "g.txt"), "two\n")
	gitenvtest.Git(t, clone, "add", ".")
	gitenvtest.Git(t, clone, "-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "-q", "-m", "two")
}

func envCommandOutput(t *testing.T, env []string, repo string, args ...string) (string, error) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", append([]string{"-C", repo}, args...)...)
	cmd.Env = env
	out, err := cmd.Output()
	return string(out), err
}
