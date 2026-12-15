package gitenv_test

import (
	"errors"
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
	gitenvtest.IsolateConfig(t)
	origin, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	gitenvtest.Git(t, clone, "config", "remote.origin.uploadpack", firingScript(t, marker))
	advanceOrigin(t, origin, "two")
	requireRefused(t, clone, marker, "remote.origin.uploadpack", "fetch", "origin")
}

func TestFetchUsesTheUploadPackOfTheGlobalConfig(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	origin, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	t.Setenv("GIT_CONFIG_GLOBAL", writeGlobalConfig(t, "[remote \"origin\"]\n\tuploadpack = "+firingScript(t, marker)+"\n"))
	advanceOrigin(t, origin, "two")
	requireRunsThroughGitenv(t, clone, marker, "fetch", "origin")
}

func TestFetchIgnoresTheReceivePackOfTheRepo(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	origin, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	gitenvtest.Git(t, clone, "config", "remote.origin.receivepack", firingScript(t, marker))
	advanceOrigin(t, origin, "two")
	requireCompleted(t, clone, marker, "fetch", "origin")
	requireSameRef(t, clone, origin, "refs/remotes/origin/main", "main")
}

func TestPushRefusesTheReceivePackOfTheRepo(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	_, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	gitenvtest.Git(t, clone, "config", "remote.origin.receivepack", firingScript(t, marker))
	commitInClone(t, clone)
	requireRefused(t, clone, marker, "remote.origin.receivepack", "push", "origin", "HEAD:refs/heads/topic")
}

func TestPushUsesTheReceivePackOfTheGlobalConfig(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	_, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	t.Setenv("GIT_CONFIG_GLOBAL", writeGlobalConfig(t, "[remote \"origin\"]\n\treceivepack = "+firingScript(t, marker)+"\n"))
	commitInClone(t, clone)
	requireRunsThroughGitenv(t, clone, marker, "push", "origin", "HEAD:refs/heads/topic")
}

func TestLsRemoteRefusesTheUploadPackOfTheRepo(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	_, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	gitenvtest.Git(t, clone, "config", "remote.origin.uploadpack", firingScript(t, marker))
	requireRefused(t, clone, marker, "remote.origin.uploadpack", "ls-remote", "origin")
}

func TestTransportVerbsResetTheVcsOfTheRepoWithoutTheAllowList(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	_, clone := originAndClone(t)
	gitenvtest.Git(t, clone, "config", "remote.origin.vcs", "trap")
	for _, args := range [][]string{{"fetch", "origin"}, {"push", "origin", "HEAD:refs/heads/topic"}, {"ls-remote", "origin"}} {
		t.Run(args[0], func(t *testing.T) {
			cmd := gitenv.CommandIn(t.Context(), clone, args...)
			out, err := envCommandOutput(t, withoutAllowList(cmd.Env), clone, "config", "--get", "remote.origin.vcs")
			if err != nil {
				t.Fatalf("remote.origin.vcs is not set under the environment of git %s: %v", args[0], err)
			}
			if strings.TrimSpace(out) != "" {
				t.Fatalf("remote.origin.vcs under the environment of git %s is %q, want it reset", args[0], out)
			}
		})
	}
}

func TestFetchCannotRunTheVcsHelperOfTheRepo(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	origin, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	prependPath(t, helperNamed(t, "git-remote-trap", marker))
	gitenvtest.Git(t, clone, "config", "remote.origin.vcs", "trap")
	advanceOrigin(t, origin, "two")
	requireBlocked(t, clone, marker, "transport '' not allowed", "fetch", "origin")
}

func TestFetchCannotRunTheSSHCommandOfTheRepo(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	origin, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	prependPath(t, helperNamed(t, "ssh", ""))
	gitenvtest.Git(t, clone, "config", "core.sshCommand", firingScript(t, marker))
	gitenvtest.Git(t, clone, "remote", "set-url", "origin", "127.0.0.1:"+origin)
	requireBlocked(t, clone, marker, "Could not read from remote repository", "fetch", "origin")
}

func TestFetchUsesTheSSHCommandOfTheGlobalConfig(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	origin, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	prependPath(t, helperNamed(t, "ssh", ""))
	t.Setenv("GIT_CONFIG_GLOBAL", writeGlobalConfig(t, "[core]\n\tsshCommand = "+firingScript(t, marker)+"\n"))
	gitenvtest.Git(t, clone, "remote", "set-url", "origin", "127.0.0.1:"+origin)
	requireRunsThroughGitenv(t, clone, marker, "fetch", "origin")
}

func TestFetchRefusesTheGitProxyOfTheRepo(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	origin, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	gitenvtest.Git(t, clone, "remote", "set-url", "origin", "git://127.0.0.1"+origin)
	gitenvtest.Git(t, clone, "config", "core.gitProxy", firingScript(t, marker))
	requireRefused(t, clone, marker, "core.gitproxy", "fetch", "origin")
}

func TestFetchUsesTheGitProxyOfTheGlobalConfig(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	origin, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	gitenvtest.Git(t, clone, "remote", "set-url", "origin", "git://127.0.0.1"+origin)
	t.Setenv("GIT_CONFIG_GLOBAL", writeGlobalConfig(t, "[core]\n\tgitProxy = "+firingScript(t, marker)+"\n"))
	requireRunsThroughGitenv(t, clone, marker, "fetch", "origin")
}

func TestStatusOfAPartialCloneDoesNotLazyFetchThroughTheUploadPackOfTheRepo(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	origin := gitenvtest.NewRepo(t, "main")
	content := strings.Repeat("shared line of text\n", 40)
	writeFixture(t, filepath.Join(origin, "a.txt"), content)
	gitenvtest.Git(t, origin, "add", ".")
	gitenvtest.Git(t, origin, "commit", "-q", "-m", "a")
	gitenvtest.Git(t, origin, "config", "uploadpack.allowFilter", "true")
	marker := filepath.Join(t.TempDir(), "fired")
	script := filepath.Join(t.TempDir(), "upload.sh")
	writeExecutable(t, script, "#!/bin/sh\necho fired >> '"+marker+"'\nexec git-upload-pack \"$@\"\n")
	renamedClone := func() string {
		clone := filepath.Join(t.TempDir(), "partial")
		gitenvtest.Git(t, origin, "clone", "-q", "--no-checkout", "--filter=blob:none", "file://"+origin, clone)
		gitenvtest.Git(t, clone, "read-tree", "HEAD")
		gitenvtest.Git(t, clone, "config", "remote.origin.uploadpack", script)
		gitenvtest.Git(t, clone, "rm", "-q", "--cached", "a.txt")
		writeFixture(t, filepath.Join(clone, "b.txt"), content+"moved\n")
		gitenvtest.Git(t, clone, "add", "b.txt")
		return clone
	}
	rawGit(t, renamedClone(), "status", "--short")
	if !fired(marker) {
		t.Fatal("control: raw git status did not lazy-fetch through the upload-pack of the repo")
	}
	removeMarker(t, marker)
	out, err := gitenvOutput(t, renamedClone(), "status", "--short")
	if err == nil || !strings.Contains(string(out), "from promisor remote") {
		t.Fatalf("git status = %v, want git's promisor failure with lazy fetch disabled\n%s", err, out)
	}
	if fired(marker) {
		t.Fatal("git status ran the upload-pack the repo sets")
	}
}

func TestFetchCannotRunTheCredentialHelperOfTheRepo(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	t.Setenv("GIT_TERMINAL_PROMPT", "0")
	marker := filepath.Join(t.TempDir(), "fired")
	_, clone := originAndClone(t)
	gitenvtest.Git(t, clone, "config", "credential.helper", firingScript(t, marker))
	gitenvtest.Git(t, clone, "remote", "set-url", "origin", unauthorisedServer(t).URL+"/repo.git")
	requireBlocked(t, clone, marker, "terminal prompts disabled", "fetch", "origin")
}

func TestFetchUsesTheCredentialHelperOfTheGlobalConfig(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	t.Setenv("GIT_TERMINAL_PROMPT", "0")
	marker := filepath.Join(t.TempDir(), "fired")
	_, clone := originAndClone(t)
	t.Setenv("GIT_CONFIG_GLOBAL", writeGlobalConfig(t, "[credential]\n\thelper = "+firingScript(t, marker)+"\n"))
	gitenvtest.Git(t, clone, "remote", "set-url", "origin", unauthorisedServer(t).URL+"/repo.git")
	requireRunsThroughGitenv(t, clone, marker, "fetch", "origin")
}

func TestFetchCannotRunTheAskPassOfTheRepo(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	t.Setenv("GIT_TERMINAL_PROMPT", "0")
	marker := filepath.Join(t.TempDir(), "fired")
	_, clone := originAndClone(t)
	gitenvtest.Git(t, clone, "config", "core.askPass", firingScript(t, marker))
	gitenvtest.Git(t, clone, "remote", "set-url", "origin", unauthorisedServer(t).URL+"/repo.git")
	requireBlocked(t, clone, marker, "terminal prompts disabled", "fetch", "origin")
}

func TestFetchCannotOpenTheExtTransportOfTheRepo(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	_, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	gitenvtest.Git(t, clone, "config", "protocol.ext.allow", "always")
	gitenvtest.Git(t, clone, "remote", "set-url", "origin", "ext::"+firingScript(t, marker))
	requireBlocked(t, clone, marker, "transport 'ext' not allowed", "fetch", "origin")
}

func TestFetchCannotOpenTheExtTransportThroughInsteadOf(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	_, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	gitenvtest.Git(t, clone, "config", "protocol.ext.allow", "always")
	gitenvtest.Git(t, clone, "config", "url.ext::"+firingScript(t, marker)+".insteadOf", "alias")
	gitenvtest.Git(t, clone, "remote", "set-url", "origin", "alias")
	requireBlocked(t, clone, marker, "transport 'ext' not allowed", "fetch", "origin")
}

func TestPushCannotOpenTheExtTransportThroughPushInsteadOf(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	origin, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	gitenvtest.Git(t, clone, "config", "protocol.ext.allow", "always")
	gitenvtest.Git(t, clone, "config", "url.ext::"+firingScript(t, marker)+".pushInsteadOf", origin)
	commitInClone(t, clone)
	requireBlocked(t, clone, marker, "transport 'ext' not allowed", "push", "origin", "HEAD:refs/heads/topic")
}

func TestPushCannotRunThePrePushHookOfTheRepo(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	marker := filepath.Join(t.TempDir(), "fired")
	_, control := originAndClone(t)
	gitenvtest.Git(t, control, "config", "core.hooksPath", hooksWithPrePush(t, marker))
	commitInClone(t, control)
	requireRawFires(t, control, marker, "push", "origin", "HEAD:refs/heads/topic")

	origin, clone := originAndClone(t)
	gitenvtest.Git(t, clone, "config", "core.hooksPath", hooksWithPrePush(t, marker))
	commitInClone(t, clone)
	requireCompleted(t, clone, marker, "push", "origin", "HEAD:refs/heads/topic")
	requireSameRef(t, origin, clone, "refs/heads/topic", "HEAD")
}

func TestPushUsesTheHooksPathOfTheGlobalConfig(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	_, clone := originAndClone(t)
	marker := filepath.Join(t.TempDir(), "fired")
	t.Setenv("GIT_CONFIG_GLOBAL", writeGlobalConfig(t, "[core]\n\thooksPath = "+hooksWithPrePush(t, marker)+"\n"))
	commitInClone(t, clone)
	requireRunsThroughGitenv(t, clone, marker, "push", "origin", "HEAD:refs/heads/topic")
}

func TestPushRefusesTheRecurseSubmodulesOption(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	_, clone := originAndClone(t)
	requireRefusal(t, gitenv.Command(t.Context(), "-C", clone, "push", "--recurse-submodules=on-demand", "origin", "HEAD:refs/heads/topic"), "recurse-submodules")
}

func TestFetchRefusesTheRecurseSubmodulesOption(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	_, clone := originAndClone(t)
	requireRefusal(t, gitenv.Command(t.Context(), "-C", clone, "fetch", "--recurse-submodules", "origin"), "recurse-submodules")
}

func TestPushDisablesRecursionIntoSubmodulesOfTheRepo(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	controlBare, controlInner, control := pushRecursionFixture(t)
	gitenvtest.Git(t, control, "config", "push.recurseSubmodules", "on-demand")
	rawGit(t, control, "push", "origin", "HEAD:refs/heads/topic")
	if !hasObject(t, controlBare, gitenvtest.Git(t, controlInner, "rev-parse", "HEAD")) {
		t.Fatal("control: raw push with push.recurseSubmodules=on-demand did not push the submodule commit to its remote")
	}

	bare, inner, clone := pushRecursionFixture(t)
	gitenvtest.Git(t, clone, "config", "push.recurseSubmodules", "on-demand")
	if out, err := gitenvOutput(t, clone, "push", "origin", "HEAD:refs/heads/topic"); err != nil {
		t.Fatalf("git push: %v\n%s", err, out)
	}
	if hasObject(t, bare, gitenvtest.Git(t, inner, "rev-parse", "HEAD")) {
		t.Fatal("git push under gitenv pushed the submodule commit to its remote")
	}
}

func hasObject(t *testing.T, repo, sha string) bool {
	t.Helper()
	return exec.CommandContext(t.Context(), "git", "-C", repo, "cat-file", "-e", sha).Run() == nil
}

func TestFetchDisablesRecursionIntoSubmodulesOfTheRepo(t *testing.T) {
	for _, key := range []string{"submodule.recurse", "fetch.recurseSubmodules"} {
		t.Run(key, func(t *testing.T) {
			gitenvtest.IsolateConfig(t)
			fixture := newSubmoduleFixture(t, 2)
			fixture.bumpSubmodule(t)
			for _, clone := range fixture.clones {
				gitenvtest.Git(t, clone, "config", key, "true")
			}
			rawGit(t, fixture.clones[0], "fetch", "origin")
			if !fired(fixture.marker) {
				t.Fatalf("control: raw git fetch with %s=true did not descend into the submodule", key)
			}
			removeMarker(t, fixture.marker)
			requireCompleted(t, fixture.clones[1], fixture.marker, "fetch", "origin")
		})
	}
}

func TestRevParseOfAPartialCloneDoesNotLazyFetchThroughTheUploadPackOfTheRepo(t *testing.T) {
	gitenvtest.IsolateConfig(t)
	origin := gitenvtest.NewRepo(t, "main")
	advanceOrigin(t, origin, "one")
	gitenvtest.Git(t, origin, "config", "uploadpack.allowFilter", "true")
	clone := filepath.Join(t.TempDir(), "partial")
	gitenvtest.Git(t, filepath.Dir(clone), "clone", "-q", "--no-checkout", "--filter=tree:0", "file://"+origin, clone)
	marker := filepath.Join(t.TempDir(), "fired")
	gitenvtest.Git(t, clone, "config", "remote.origin.uploadpack", firingScript(t, marker))
	requireBlocked(t, clone, marker, "does not exist in 'HEAD'", "rev-parse", "HEAD:f.txt")
}

func TestPairsAppendedToAHardenedCommandKeepItsHardening(t *testing.T) {
	gitenvtest.IsolateConfig(t)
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

func requireBlocked(t *testing.T, repo, marker, want string, args ...string) {
	t.Helper()
	requireRawFires(t, repo, marker, args...)
	out, err := gitenvOutput(t, repo, args...)
	if err == nil {
		t.Fatalf("git %s succeeded, want a failure from git's transport\n%s", strings.Join(args, " "), out)
	}
	if !strings.Contains(string(out), want) {
		t.Fatalf("git %s failed with %v, want %q from git's transport\n%s", strings.Join(args, " "), err, want, out)
	}
	if fired(marker) {
		t.Fatalf("git %s ran the program the repo sets", strings.Join(args, " "))
	}
}

func requireCompleted(t *testing.T, repo, marker string, args ...string) {
	t.Helper()
	out, err := gitenvOutput(t, repo, args...)
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	if fired(marker) {
		t.Fatalf("git %s ran the program the repo sets", strings.Join(args, " "))
	}
}

func requireRefused(t *testing.T, repo, marker, key string, args ...string) {
	t.Helper()
	requireRawFires(t, repo, marker, args...)
	requireRefusal(t, gitenv.Command(t.Context(), append([]string{"-C", repo}, args...)...), key)
	if fired(marker) {
		t.Fatalf("git %s ran the program the repo sets", strings.Join(args, " "))
	}
}

func requireRunsThroughGitenv(t *testing.T, repo, marker string, args ...string) {
	t.Helper()
	out, err := gitenvOutput(t, repo, args...)
	if isGitenvError(err) {
		t.Fatalf("git %s was refused by gitenv: %v", strings.Join(args, " "), err)
	}
	if err != nil {
		t.Logf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	if !fired(marker) {
		t.Fatalf("git %s did not run the program of the global configuration: it must be kept", strings.Join(args, " "))
	}
}

func requireRawFires(t *testing.T, repo, marker string, args ...string) {
	t.Helper()
	rawGit(t, repo, args...)
	if !fired(marker) {
		t.Fatalf("control: raw git %s did not run the program the repo sets", strings.Join(args, " "))
	}
	removeMarker(t, marker)
}

func requireSameRef(t *testing.T, repo, origin, ref, originRef string) {
	t.Helper()
	if got, want := gitenvtest.Git(t, repo, "rev-parse", ref), gitenvtest.Git(t, origin, "rev-parse", originRef); got != want {
		t.Fatalf("%s is %s, want %s from the remote", ref, got, want)
	}
}

func gitenvOutput(t *testing.T, repo string, args ...string) ([]byte, error) {
	t.Helper()
	return gitenv.Command(t.Context(), append([]string{"-C", repo}, args...)...).CombinedOutput()
}

func isGitenvError(err error) bool {
	var settings gitenv.SettingsError
	var upload gitenv.UploadPackRefusalError
	var recursion gitenv.RecursionRefusalError
	var config gitenv.ConfigRefusalError
	var commandConfig gitenv.CommandConfigRefusalError
	var programOption gitenv.ProgramOptionRefusalError
	var origin gitenv.OriginRefusalError
	var globalOption gitenv.UnknownGlobalOptionError
	var redirect gitenv.GlobalRedirectRefusalError
	return errors.As(err, &settings) || errors.As(err, &upload) || errors.As(err, &recursion) || errors.As(err, &config) ||
		errors.As(err, &commandConfig) || errors.As(err, &programOption) || errors.As(err, &origin) || errors.As(err, &globalOption) ||
		errors.As(err, &redirect)
}

func withoutAllowList(env []string) []string {
	var kept []string
	for _, entry := range env {
		if !strings.HasPrefix(entry, "GIT_ALLOW_PROTOCOL=") {
			kept = append(kept, entry)
		}
	}
	return kept
}

func pushRecursionFixture(t *testing.T) (string, string, string) {
	t.Helper()
	bare := filepath.Join(t.TempDir(), "sub.git")
	gitenvtest.Git(t, t.TempDir(), "init", "-q", "--bare", "-b", "main", bare)
	seed := gitenvtest.NewRepo(t, "main")
	gitenvtest.Git(t, seed, "push", "-q", bare, "main")
	super := gitenvtest.NewRepo(t, "main")
	mustGit(t, super, "-c", "protocol.file.allow=always", "submodule", "add", bare, "sub")
	gitenvtest.Git(t, super, "-c", "user.name=fixture", "-c", "user.email=fixture@example.invalid", "commit", "-q", "-m", "submodule")
	clone := filepath.Join(t.TempDir(), "clone")
	gitenvtest.Git(t, filepath.Dir(clone), "clone", "-q", super, clone)
	mustGit(t, clone, "-c", "protocol.file.allow=always", "submodule", "update", "--init", "-q")
	inner := filepath.Join(clone, "sub")
	gitenvtest.Git(t, inner, "checkout", "-q", "-B", "main")
	commitInClone(t, inner)
	gitenvtest.Git(t, clone, "add", "sub")
	gitenvtest.Git(t, clone, "-c", "user.name=test", "-c", "user.email=test@example.com", "commit", "-q", "-m", "bump")
	return bare, inner, clone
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
	return hooksWithHook(t, "pre-push", marker)
}

func hooksWithHook(t *testing.T, name, marker string) string {
	t.Helper()
	dir := t.TempDir()
	writeExecutable(t, filepath.Join(dir, name), "#!/bin/sh\necho fired >> '"+marker+"'\nexit 0\n")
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
