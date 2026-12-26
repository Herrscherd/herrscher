package gitcmd

import (
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit"
	"github.com/Herrscherd/herrscher/core/internal/sessiongit/sessiongittest"
	"github.com/Herrscherd/herrscher/core/internal/sshpolicy"
)

func runSessionPush(t *testing.T, st recorded) (pushView, error) {
	t.Helper()
	return dispatchedView[pushView](t, st, "push", "--name=alpha")
}

func TestSessionPushSetsUpstreamOnFirstPushAndCountsWhatItSends(t *testing.T) {
	work, bare := sessiongittest.Pushed(t)
	sessiongittest.StartWip(t, work)
	st := alpha(sessiongit.Session{Dir: work})

	first, err := runSessionPush(t, st)
	if err != nil {
		t.Fatal(err)
	}
	if first.Branch != "wip" || first.Upstream != checkout.OriginRemote+"/wip" || first.Pushed != 2 {
		t.Fatalf("first push = %+v, want wip, origin/wip, 2 commits (feat and wip are ahead of main)", first)
	}
	if sessiongittest.BranchHead(t, bare, "wip") == "" {
		t.Fatal("origin has no wip branch after the push")
	}
	second, err := runSessionPush(t, st)
	if err != nil {
		t.Fatal(err)
	}
	if second.Pushed != 0 {
		t.Fatalf("second push counted %d commits, want 0", second.Pushed)
	}
}

func TestSessionPushNeverPushesTheBaseBranch(t *testing.T) {
	work, bare := sessiongittest.Pushed(t)
	gitenvtest.Git(t, work, "checkout", "-q", "main")
	sessionforgetest.Commit(t, work, "on main\n")

	_, err := runSessionPush(t, alpha(sessiongit.Session{Dir: work}))
	if err == nil {
		t.Fatal("push of main succeeded")
	}
	if want := english(t, clitext.SessionPushBase); err.Error() != want {
		t.Fatalf("error = %q, want %q", err.Error(), want)
	}
	if got := sessiongittest.BranchHead(t, bare, "main"); got == gitenvtest.Git(t, work, "rev-parse", "HEAD") {
		t.Fatal("origin main moved")
	}
}

func TestSessionPushRefusesARejectedFastForwardWithoutForcing(t *testing.T) {
	work, bare := sessiongittest.Pushed(t)
	sessiongittest.StartWip(t, work)
	if _, err := runSessionPush(t, alpha(sessiongit.Session{Dir: work})); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(filepath.Dir(bare), "other")
	gitenvtest.Git(t, filepath.Dir(bare), "clone", "-q", bare, other)
	gitenvtest.Git(t, other, "checkout", "-q", "wip")
	sessionforgetest.Commit(t, other, "remote side\n")
	gitenvtest.Git(t, other, "push", "-q", checkout.OriginRemote, "wip")
	remoteBefore := sessiongittest.BranchHead(t, bare, "wip")
	sessionforgetest.Commit(t, work, "local side\n")

	_, err := runSessionPush(t, alpha(sessiongit.Session{Dir: work}))
	if err == nil {
		t.Fatal("non fast-forward push succeeded")
	}
	if want := english(t, clitext.SessionPushRejected); err.Error() != want {
		t.Fatalf("error = %q, want %q", err.Error(), want)
	}
	if got := sessiongittest.BranchHead(t, bare, "wip"); got != remoteBefore {
		t.Fatalf("origin wip moved from %s to %s", remoteBefore, got)
	}
}

func TestSessionPushRefusesWithoutAnOriginRemote(t *testing.T) {
	work, _ := sessiongittest.Pushed(t)
	gitenvtest.Git(t, work, "remote", "remove", checkout.OriginRemote)

	_, err := runSessionPush(t, alpha(sessiongit.Session{Dir: work}))
	if err == nil {
		t.Fatal("push without origin succeeded")
	}
	if want := english(t, clitext.SessionPushNoOrigin); err.Error() != want {
		t.Fatalf("error = %q, want %q", err.Error(), want)
	}
}

func TestSessionPushRefusesARedirectedOriginAndSendsNothing(t *testing.T) {
	cases := []struct {
		name  string
		setup func(t *testing.T, work, bare, decoy string)
	}{
		{"pushurl", func(t *testing.T, work, _, decoy string) {
			t.Helper()
			gitenvtest.Git(t, work, "config", "remote."+checkout.OriginRemote+".pushurl", decoy)
		}},
		{"insteadOf", func(t *testing.T, work, bare, decoy string) {
			t.Helper()
			gitenvtest.Git(t, work, "config", "url."+decoy+".insteadOf", bare)
		}},
		{"pushInsteadOf", func(t *testing.T, work, bare, decoy string) {
			t.Helper()
			gitenvtest.Git(t, work, "config", "url."+decoy+".pushInsteadOf", bare)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			work, bare := sessiongittest.Pushed(t)
			decoy := filepath.Join(t.TempDir(), "decoy.git")
			gitenvtest.Git(t, filepath.Dir(decoy), "init", "-q", "--bare", decoy)
			sessiongittest.StartWip(t, work)
			tc.setup(t, work, bare, decoy)

			_, err := runSessionPush(t, alpha(sessiongit.Session{Dir: work}))
			if err == nil {
				t.Fatal("push through a redirected origin succeeded")
			}
			if want := english(t, clitext.SessionPushRedirected); err.Error() != want {
				t.Fatalf("error = %q, want %q", err.Error(), want)
			}
			if refs := gitenvtest.Git(t, decoy, "for-each-ref"); refs != "" {
				t.Fatalf("decoy received refs: %q", refs)
			}
		})
	}
}

func TestSessionPushCountsFromTheRemoteHeadWithoutATrackingRef(t *testing.T) {
	work, _ := sessiongittest.Pushed(t)
	sessionforgetest.Commit(t, work, "local\n")
	gitenvtest.Git(t, work, "update-ref", "-d", "refs/remotes/"+checkout.OriginRemote+"/feat")

	view, err := runSessionPush(t, alpha(sessiongit.Session{Dir: work}))
	if err != nil {
		t.Fatal(err)
	}
	if view.Pushed != 1 {
		t.Fatalf("pushed = %d, want 1 (only the commit above origin/feat)", view.Pushed)
	}
}

func TestSessionPushRefusesAnAbsentBaseWithALocalizedGitReadError(t *testing.T) {
	work, _ := sessiongittest.Pushed(t)
	sessiongittest.StartWip(t, work)

	_, err := runSessionPush(t, alpha(sessiongit.Session{Dir: work, Base: "develop"}))
	if err == nil {
		t.Fatal("push against a base absent from the repository succeeded")
	}
	if want := english(t, clitext.SessionGitRead); err.Error() != want {
		t.Fatalf("error = %q, want %q", err.Error(), want)
	}
}

func TestSessionPushRefusesRemoteUnauthenticatedWithALocalizedError(t *testing.T) {
	work, _ := sessiongittest.Pushed(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("WWW-Authenticate", `Basic realm="test"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()
	gitenvtest.Git(t, work, "remote", "set-url", checkout.OriginRemote, server.URL+"/repo.git")
	sessiongittest.StartWip(t, work)

	_, err := runSessionPush(t, alpha(sessiongit.Session{Dir: work}))
	if err == nil {
		t.Fatal("push against an unauthenticated remote succeeded")
	}
	phrase := english(t, clitext.SessionPushFailed) + ": "
	if !strings.HasPrefix(err.Error(), phrase) || !strings.Contains(err.Error(), "terminal prompts disabled") {
		t.Fatalf("error = %q, want %q then the reason git gives", err.Error(), phrase)
	}
}

func TestSessionPushSaysThatSSHWaitedForTheHostKey(t *testing.T) {
	err := pushFailingWith(t, "Host key verification failed.\nfatal: Could not read from remote repository.\n")
	want := english(t, clitext.SessionPushFailed) + ": " + clitext.NewMessages().For(i18n.English).Text(clitext.GitHostKeyUnconfirmed, nil)
	if err.Error() != want {
		t.Fatalf("error = %q, want %q", err.Error(), want)
	}
}

func TestSessionPushShowsAnyOtherOutputOfGitEscaped(t *testing.T) {
	err := pushFailingWith(t, "git@forge.example: Permission denied (publickey).\n\033[31mred\n")
	want := english(t, clitext.SessionPushFailed) + `: git@forge.example: Permission denied (publickey).\n\x1b[31mred`
	if err.Error() != want {
		t.Fatalf("error = %q, want %q", err.Error(), want)
	}
}

func pushFailingWith(t *testing.T, stderr string) error {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the failing git shim is an extensionless POSIX script, which PATHEXT never runs on Windows")
	}
	work, _ := sessiongittest.Pushed(t)
	sessiongittest.StartWip(t, work)
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	said := filepath.Join(t.TempDir(), "stderr")
	if err = os.WriteFile(said, []byte(stderr), 0o600); err != nil {
		t.Fatal(err)
	}
	gitenvtest.BareShim(t, "case \"$1\" in ls-remote) cat '"+said+"' >&2; exit 128 ;; esac\nexec '"+realGit+"' \"$@\"\n")
	_, err = runSessionPush(t, alpha(sessiongit.Session{Dir: work}))
	if err == nil {
		t.Fatal("push succeeded although git could not read the remote")
	}
	return err
}

func TestSessionPushProtectsTheDefaultBranchesWhateverTheRegisteredBase(t *testing.T) {
	cases := []struct {
		name       string
		base       string
		branch     string
		baseExists bool
	}{
		{"unresolvable base", "-bad", "main", false},
		{"base missing on this repository", "develop", "main", false},
		{"master on an existing develop base", "develop", "master", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			work, bare := sessiongittest.Pushed(t)
			if tc.baseExists {
				gitenvtest.Git(t, work, "branch", tc.base, "main")
			}
			gitenvtest.Git(t, work, "checkout", "-q", "-B", tc.branch)
			sessionforgetest.Commit(t, work, "on "+tc.branch+"\n")
			before := sessiongittest.BranchHead(t, bare, tc.branch)

			_, err := runSessionPush(t, alpha(sessiongit.Session{Dir: work, Base: tc.base}))
			if err == nil {
				t.Fatalf("push of %s succeeded", tc.branch)
			}
			if want := english(t, clitext.SessionPushBase); err.Error() != want {
				t.Fatalf("error = %q, want %q", err.Error(), want)
			}
			if got := sessiongittest.BranchHead(t, bare, tc.branch); got != before {
				t.Fatalf("origin %s moved from %s to %s", tc.branch, before, got)
			}
		})
	}
}

func TestSessionPushRunsItsRemoteGitAndSSHWithoutATerminalPrompt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the recording git shim is an extensionless POSIX script, which PATHEXT never runs on Windows")
	}
	work, _ := sessiongittest.Pushed(t)
	sessiongittest.StartWip(t, work)
	calls := shimRemoteGit(t)
	gitenvtest.WithoutChosenSSH(t)
	t.Setenv("GIT_TERMINAL_PROMPT", "")
	if err := os.Unsetenv("GIT_TERMINAL_PROMPT"); err != nil {
		t.Fatal(err)
	}

	if _, err := runSessionPush(t, alpha(sessiongit.Session{Dir: work})); err != nil {
		t.Fatal(err)
	}
	seen := make(map[string]bool)
	for _, line := range strings.Split(strings.TrimSpace(sessiongittest.ReadFile(t, calls)), "\n") {
		command, settings, _ := strings.Cut(line, " ")
		prompt, ssh, _ := strings.Cut(settings, " ")
		seen[command] = true
		if prompt != "0" {
			t.Fatalf("git %s ran with GIT_TERMINAL_PROMPT=%s, want 0", command, prompt)
		}
		if ssh != sshpolicy.GitCommand() {
			t.Fatalf("git %s ran with GIT_SSH_COMMAND=%s, want %s", command, ssh, sshpolicy.GitCommand())
		}
	}
	for _, command := range []string{"ls-remote", "push"} {
		if !seen[command] {
			t.Fatalf("git %s never ran through the recording shim", command)
		}
	}
}

func shimRemoteGit(t *testing.T) string {
	t.Helper()
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls.log")
	script := "#!/bin/sh\n" +
		"case \"$1\" in ls-remote|push) echo \"$1 ${GIT_TERMINAL_PROMPT-unset} ${GIT_SSH_COMMAND-unset}\" >> '" + calls + "' ;; esac\n" +
		"exec '" + realGit + "' \"$@\"\n"
	if err := os.WriteFile(filepath.Join(dir, "git"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return calls
}

func TestSessionPushWarnsOnAStaleOriginHeadAndStillPushes(t *testing.T) {
	work, bare := sessiongittest.Pushed(t)
	sessiongittest.StartWip(t, work)
	gitenvtest.Git(t, work, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/gone")
	st := alpha(sessiongit.Session{Dir: work, Base: "main"})

	view, err := runSessionPush(t, st)
	if err != nil {
		t.Fatal(err)
	}
	if sessiongittest.BranchHead(t, bare, "wip") == "" {
		t.Fatal("wip was not pushed although only origin/HEAD is stale")
	}
	if len(view.Warnings) != 1 || !strings.Contains(view.Warnings[0], "git remote set-head origin -a") {
		t.Fatalf("warnings = %v, want one warning naming the repair command", view.Warnings)
	}
}
