package host

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/sessiondiff"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
	"github.com/Herrscherd/herrscher/core/internal/sshpolicy"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func writePushRegistry(t *testing.T, st *state.State) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	mountTestLeaf(t, reg, func(name func(string) contracts.Name) contracts.LeafNode {
		return sessionPushVerb(name, clitext.NewMessages(), fixedLanguage(i18n.English), st)
	})
	return reg
}

func runSessionPush(t *testing.T, st *state.State) (sessionPushView, error) {
	t.Helper()
	res, err := writePushRegistry(t, st).Dispatch(t.Context(), []string{nsSession, "push", "--name=alpha"})
	if err != nil {
		return sessionPushView{}, err
	}
	out, err := renderResult(res, true)
	if err != nil {
		t.Fatal(err)
	}
	var view sessionPushView
	if err := json.Unmarshal([]byte(out), &view); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	return view, nil
}

func branchOnBare(t *testing.T, bare, branch string) string {
	t.Helper()
	return gitOutput(t, bare, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch)
}

func refOnBare(t *testing.T, bare, branch string) string {
	t.Helper()
	return gitOutput(t, bare, "for-each-ref", "--format=%(objectname)", "refs/heads/"+branch)
}

func newWipBranch(t *testing.T, work string) {
	t.Helper()
	gitIn(t.Context(), t, work, "checkout", "-q", "-b", "wip")
	sessionforgetest.Commit(t, work, "wip\n")
}

func TestSessionPushSetsUpstreamOnFirstPushAndCountsWhatItSends(t *testing.T) {
	work, bare := gitFixture(t)
	newWipBranch(t, work)
	st := alphaGitState(t, state.Session{Dir: work})

	first, err := runSessionPush(t, st)
	if err != nil {
		t.Fatal(err)
	}
	if first.Branch != "wip" || first.Upstream != checkout.OriginRemote+"/wip" || first.Pushed != 2 {
		t.Fatalf("first push = %+v, want wip, origin/wip, 2 commits (feat and wip are ahead of main)", first)
	}
	if branchOnBare(t, bare, "wip") == "" {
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
	work, bare := gitFixture(t)
	gitIn(t.Context(), t, work, "checkout", "-q", "main")
	sessionforgetest.Commit(t, work, "on main\n")

	_, err := runSessionPush(t, alphaGitState(t, state.Session{Dir: work}))
	if err == nil {
		t.Fatal("push of main succeeded")
	}
	if want := englishSessionGitText(t, clitext.SessionPushBase); err.Error() != want {
		t.Fatalf("error = %q, want %q", err.Error(), want)
	}
	if got := branchOnBare(t, bare, "main"); got == gitOutput(t, work, "rev-parse", "HEAD") {
		t.Fatal("origin main moved")
	}
}

func TestSessionPushRefusesARejectedFastForwardWithoutForcing(t *testing.T) {
	work, bare := gitFixture(t)
	newWipBranch(t, work)
	if _, err := runSessionPush(t, alphaGitState(t, state.Session{Dir: work})); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(filepath.Dir(bare), "other")
	gitIn(t.Context(), t, filepath.Dir(bare), "clone", "-q", bare, other)
	gitIn(t.Context(), t, other, "checkout", "-q", "wip")
	sessionforgetest.Commit(t, other, "remote side\n")
	gitIn(t.Context(), t, other, "push", "-q", checkout.OriginRemote, "wip")
	remoteBefore := branchOnBare(t, bare, "wip")
	sessionforgetest.Commit(t, work, "local side\n")

	_, err := runSessionPush(t, alphaGitState(t, state.Session{Dir: work}))
	if err == nil {
		t.Fatal("non fast-forward push succeeded")
	}
	if want := englishSessionGitText(t, clitext.SessionPushRejected); err.Error() != want {
		t.Fatalf("error = %q, want %q", err.Error(), want)
	}
	if got := branchOnBare(t, bare, "wip"); got != remoteBefore {
		t.Fatalf("origin wip moved from %s to %s", remoteBefore, got)
	}
}

func TestSessionPushRefusesWithoutAnOriginRemote(t *testing.T) {
	work, _ := gitFixture(t)
	gitIn(t.Context(), t, work, "remote", "remove", checkout.OriginRemote)

	_, err := runSessionPush(t, alphaGitState(t, state.Session{Dir: work}))
	if err == nil {
		t.Fatal("push without origin succeeded")
	}
	if want := englishSessionGitText(t, clitext.SessionPushNoOrigin); err.Error() != want {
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
			gitIn(t.Context(), t, work, "config", "remote."+checkout.OriginRemote+".pushurl", decoy)
		}},
		{"insteadOf", func(t *testing.T, work, bare, decoy string) {
			t.Helper()
			gitIn(t.Context(), t, work, "config", "url."+decoy+".insteadOf", bare)
		}},
		{"pushInsteadOf", func(t *testing.T, work, bare, decoy string) {
			t.Helper()
			gitIn(t.Context(), t, work, "config", "url."+decoy+".pushInsteadOf", bare)
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			work, bare := gitFixture(t)
			decoy := filepath.Join(t.TempDir(), "decoy.git")
			gitIn(t.Context(), t, filepath.Dir(decoy), "init", "-q", "--bare", decoy)
			newWipBranch(t, work)
			tc.setup(t, work, bare, decoy)

			_, err := runSessionPush(t, alphaGitState(t, state.Session{Dir: work}))
			if err == nil {
				t.Fatal("push through a redirected origin succeeded")
			}
			if want := englishSessionGitText(t, clitext.SessionPushRedirected); err.Error() != want {
				t.Fatalf("error = %q, want %q", err.Error(), want)
			}
			if refs := gitOutput(t, decoy, "for-each-ref"); refs != "" {
				t.Fatalf("decoy received refs: %q", refs)
			}
		})
	}
}

func TestSessionPushCountsFromTheRemoteHeadWithoutATrackingRef(t *testing.T) {
	work, _ := gitFixture(t)
	sessionforgetest.Commit(t, work, "local\n")
	gitIn(t.Context(), t, work, "update-ref", "-d", "refs/remotes/"+checkout.OriginRemote+"/feat")

	view, err := runSessionPush(t, alphaGitState(t, state.Session{Dir: work}))
	if err != nil {
		t.Fatal(err)
	}
	if view.Pushed != 1 {
		t.Fatalf("pushed = %d, want 1 (only the commit above origin/feat)", view.Pushed)
	}
}

func TestSessionPushRefusesAnAbsentBaseWithALocalizedGitReadError(t *testing.T) {
	work, _ := gitFixture(t)
	newWipBranch(t, work)

	_, err := runSessionPush(t, alphaGitState(t, state.Session{Dir: work, Base: "develop"}))
	if err == nil {
		t.Fatal("push against a base absent from the repository succeeded")
	}
	if want := englishSessionGitText(t, clitext.SessionGitRead); err.Error() != want {
		t.Fatalf("error = %q, want %q", err.Error(), want)
	}
}

func TestSessionPushRefusesRemoteUnauthenticatedWithALocalizedError(t *testing.T) {
	work, _ := gitFixture(t)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("WWW-Authenticate", `Basic realm="test"`)
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer server.Close()
	gitIn(t.Context(), t, work, "remote", "set-url", checkout.OriginRemote, server.URL+"/repo.git")
	newWipBranch(t, work)

	_, err := runSessionPush(t, alphaGitState(t, state.Session{Dir: work}))
	if err == nil {
		t.Fatal("push against an unauthenticated remote succeeded")
	}
	phrase := englishSessionGitText(t, clitext.SessionPushFailed) + ": "
	if !strings.HasPrefix(err.Error(), phrase) || !strings.Contains(err.Error(), "terminal prompts disabled") {
		t.Fatalf("error = %q, want %q then the reason git gives", err.Error(), phrase)
	}
}

func TestSessionPushSaysThatSSHWaitedForTheHostKey(t *testing.T) {
	err := pushFailingWith(t, "Host key verification failed.\nfatal: Could not read from remote repository.\n")
	want := englishSessionGitText(t, clitext.SessionPushFailed) + ": " + clitext.NewMessages().For(i18n.English).Text(clitext.GitHostKeyUnconfirmed, nil)
	if err.Error() != want {
		t.Fatalf("error = %q, want %q", err.Error(), want)
	}
}

func TestSessionPushShowsAnyOtherOutputOfGitEscaped(t *testing.T) {
	err := pushFailingWith(t, "git@forge.example: Permission denied (publickey).\n\033[31mred\n")
	want := englishSessionGitText(t, clitext.SessionPushFailed) + `: git@forge.example: Permission denied (publickey).\n\x1b[31mred`
	if err.Error() != want {
		t.Fatalf("error = %q, want %q", err.Error(), want)
	}
}

func pushFailingWith(t *testing.T, stderr string) error {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the failing git shim is an extensionless POSIX script, which PATHEXT never runs on Windows")
	}
	work, _ := gitFixture(t)
	newWipBranch(t, work)
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	said := filepath.Join(t.TempDir(), "stderr")
	if err = os.WriteFile(said, []byte(stderr), 0o600); err != nil {
		t.Fatal(err)
	}
	gitenvtest.BareShim(t, "case \"$1\" in ls-remote) cat '"+said+"' >&2; exit 128 ;; esac\nexec '"+realGit+"' \"$@\"\n")
	_, err = runSessionPush(t, alphaGitState(t, state.Session{Dir: work}))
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
			work, bare := gitFixture(t)
			if tc.baseExists {
				gitIn(t.Context(), t, work, "branch", tc.base, "main")
			}
			gitIn(t.Context(), t, work, "checkout", "-q", "-B", tc.branch)
			sessionforgetest.Commit(t, work, "on "+tc.branch+"\n")
			before := refOnBare(t, bare, tc.branch)

			_, err := runSessionPush(t, alphaGitState(t, state.Session{Dir: work, Base: tc.base}))
			if err == nil {
				t.Fatalf("push of %s succeeded", tc.branch)
			}
			if want := englishSessionGitText(t, clitext.SessionPushBase); err.Error() != want {
				t.Fatalf("error = %q, want %q", err.Error(), want)
			}
			if got := refOnBare(t, bare, tc.branch); got != before {
				t.Fatalf("origin %s moved from %s to %s", tc.branch, before, got)
			}
		})
	}
}

func TestSessionPushRunsItsRemoteGitAndSSHWithoutATerminalPrompt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the recording git shim is an extensionless POSIX script, which PATHEXT never runs on Windows")
	}
	work, _ := gitFixture(t)
	newWipBranch(t, work)
	calls := shimRemoteGit(t)
	gitenvtest.WithoutChosenSSH(t)
	t.Setenv("GIT_TERMINAL_PROMPT", "")
	if err := os.Unsetenv("GIT_TERMINAL_PROMPT"); err != nil {
		t.Fatal(err)
	}

	if _, err := runSessionPush(t, alphaGitState(t, state.Session{Dir: work})); err != nil {
		t.Fatal(err)
	}
	seen := make(map[string]bool)
	for _, line := range strings.Split(strings.TrimSpace(readFileOrFail(t, calls)), "\n") {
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

func readFileOrFail(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func TestProtectedBranchesIgnoresAStaleOriginHeadButKeepsTheDefaults(t *testing.T) {
	repo := gitenvtest.NewRepo(t, "main")
	gitIn(t.Context(), t, repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/gone")

	names, stale, err := protectedBranches(t.Context(), repo, "origin/develop")
	if err != nil {
		t.Fatalf("protectedBranches = %v, want no error", err)
	}
	if !stale {
		t.Fatal("stale = false, want true so the push can warn")
	}
	for _, want := range []string{defaultBranchMain, defaultBranchMaster, "develop"} {
		if !slices.Contains(names, want) {
			t.Errorf("protectedBranches = %v, want %s protected", names, want)
		}
	}
	if slices.Contains(names, "gone") {
		t.Errorf("protectedBranches = %v, want the stale name ignored", names)
	}
}

func TestProtectedBranchesPropagatesAGitFailure(t *testing.T) {
	_, _, err := protectedBranches(t.Context(), t.TempDir(), "")
	if !errors.Is(err, sessiondiff.ErrGit) {
		t.Fatalf("protectedBranches outside a repository = %v, want ErrGit", err)
	}
}

func TestSessionPushWarnsOnAStaleOriginHeadAndStillPushes(t *testing.T) {
	work, bare := gitFixture(t)
	newWipBranch(t, work)
	gitIn(t.Context(), t, work, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/gone")
	st := alphaGitState(t, state.Session{Dir: work, Base: "main"})

	view, err := runSessionPush(t, st)
	if err != nil {
		t.Fatal(err)
	}
	if branchOnBare(t, bare, "wip") == "" {
		t.Fatal("wip was not pushed although only origin/HEAD is stale")
	}
	if len(view.Warnings) != 1 || !strings.Contains(view.Warnings[0], "git remote set-head origin -a") {
		t.Fatalf("warnings = %v, want one warning naming the repair command", view.Warnings)
	}
}

func TestProtectedBranchesKeepsTheNameOfAValidOriginHead(t *testing.T) {
	repo := gitenvtest.NewRepo(t, "main")
	gitIn(t.Context(), t, repo, "update-ref", "refs/remotes/origin/trunk", "main")
	gitIn(t.Context(), t, repo, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/trunk")

	names, _, err := protectedBranches(t.Context(), repo, "")
	if err != nil || !slices.Contains(names, "trunk") {
		t.Fatalf("protectedBranches = %v, %v, want trunk protected", names, err)
	}
}
