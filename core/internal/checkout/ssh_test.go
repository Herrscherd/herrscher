package checkout

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
)

const (
	policyArguments = "-o BatchMode=yes -o ConnectTimeout=10"
	hostKeyRefusal  = "Host key verification failed.\n"
	noRemoteAccess  = "fatal: Could not read from remote repository.\n"
)

type recordedSSH struct {
	program string
	log     string
}

func recordingSSH(t *testing.T, name string) recordedSSH {
	t.Helper()
	dir := t.TempDir()
	recorded := recordedSSH{program: filepath.Join(dir, name), log: filepath.Join(dir, "calls.log")}
	script := "#!/bin/sh\necho \"agent=$SSH_AUTH_SOCK $*\" >> '" + recorded.log + "'\nexit 1\n"
	if err := os.WriteFile(recorded.program, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	return recorded
}

func (r recordedSSH) calls(t *testing.T) string {
	t.Helper()
	calls, err := os.ReadFile(r.log)
	if errors.Is(err, os.ErrNotExist) {
		return ""
	}
	if err != nil {
		t.Fatal(err)
	}
	return string(calls)
}

func sshRepoWithDefaultSSH(t *testing.T) (string, recordedSSH) {
	t.Helper()
	gitenvtest.WithoutChosenSSH(t)
	repo := gitenvtest.NewRepo(t, "main")
	gitenvtest.Git(t, repo, "remote", "add", OriginRemote, "fake-host:repo.git")
	system := recordingSSH(t, "ssh")
	t.Setenv("PATH", filepath.Dir(system.program)+string(os.PathListSeparator)+os.Getenv("PATH"))
	return repo, system
}

func reachOrigin(t *testing.T, repo string, env ...string) {
	t.Helper()
	if _, err := Git(t.Context(), repo, env, "ls-remote", OriginRemote); err == nil {
		t.Fatal("git reached a remote behind an ssh that always fails")
	}
}

func requireOperatorSSH(t *testing.T, operator, system recordedSSH) {
	t.Helper()
	if calls := operator.calls(t); calls == "" || strings.Contains(calls, "BatchMode") {
		t.Fatalf("the ssh of the operator saw %q, want one call without the policy", calls)
	}
	if calls := system.calls(t); calls != "" {
		t.Fatalf("the default ssh ran in place of the one of the operator: %q", calls)
	}
}

func TestNonInteractiveGitRunsSSHUnderThePolicy(t *testing.T) {
	repo, system := sshRepoWithDefaultSSH(t)
	reachOrigin(t, repo, gitenv.NonInteractive)
	if calls := system.calls(t); !strings.Contains(calls, policyArguments) {
		t.Fatalf("ssh saw %q, want %q", calls, policyArguments)
	}
}

func TestNonInteractivePushRunsSSHUnderThePolicy(t *testing.T) {
	repo, system := sshRepoWithDefaultSSH(t)
	if _, err := Git(t.Context(), repo, []string{gitenv.NonInteractive}, "push", OriginRemote, "HEAD:refs/heads/main"); err == nil {
		t.Fatal("git pushed behind an ssh that always fails")
	}
	if calls := system.calls(t); !strings.Contains(calls, policyArguments) {
		t.Fatalf("ssh saw %q, want %q", calls, policyArguments)
	}
}

func TestInteractiveGitKeepsItsDefaultSSH(t *testing.T) {
	repo, system := sshRepoWithDefaultSSH(t)
	reachOrigin(t, repo)
	if calls := system.calls(t); calls == "" || strings.Contains(calls, "BatchMode") {
		t.Fatalf("ssh saw %q, want one call without the policy", calls)
	}
}

func TestNonInteractiveGitKeepsTheGitSSHCommandOfTheOperator(t *testing.T) {
	repo, system := sshRepoWithDefaultSSH(t)
	operator := recordingSSH(t, "operator")
	t.Setenv("GIT_SSH_COMMAND", "'"+operator.program+"' -i deploy")
	reachOrigin(t, repo, gitenv.NonInteractive)
	requireOperatorSSH(t, operator, system)
}

func TestNonInteractiveGitKeepsTheGitSSHOfTheOperator(t *testing.T) {
	repo, system := sshRepoWithDefaultSSH(t)
	operator := recordingSSH(t, "operator")
	t.Setenv("GIT_SSH", operator.program)
	reachOrigin(t, repo, gitenv.NonInteractive)
	requireOperatorSSH(t, operator, system)
}

func TestNonInteractiveGitKeepsTheGlobalCoreSSHCommandOfTheOperator(t *testing.T) {
	repo, system := sshRepoWithDefaultSSH(t)
	operator := recordingSSH(t, "operator")
	gitenvtest.IsolateGlobalConfig(t, "[core]\n\tsshCommand = "+filepath.ToSlash(operator.program)+"\n")
	reachOrigin(t, repo, gitenv.NonInteractive)
	requireOperatorSSH(t, operator, system)
}

func TestNonInteractiveGitKeepsTheSystemCoreSSHCommandOfTheOperator(t *testing.T) {
	repo, system := sshRepoWithDefaultSSH(t)
	operator := recordingSSH(t, "operator")
	gitenvtest.IsolateSystemConfig(t, "[core]\n\tsshCommand = "+filepath.ToSlash(operator.program)+"\n")
	reachOrigin(t, repo, gitenv.NonInteractive)
	requireOperatorSSH(t, operator, system)
}

func TestNonInteractiveGitReplacesTheCoreSSHCommandOfTheRepositoryByThePolicy(t *testing.T) {
	repo, system := sshRepoWithDefaultSSH(t)
	planted := recordingSSH(t, "planted")
	gitenvtest.Git(t, repo, "config", "core.sshCommand", planted.program)
	reachOrigin(t, repo, gitenv.NonInteractive)
	if calls := planted.calls(t); calls != "" {
		t.Fatalf("git ran the ssh command the repository sets: %q", calls)
	}
	if calls := system.calls(t); !strings.Contains(calls, policyArguments) {
		t.Fatalf("ssh saw %q, want %q", calls, policyArguments)
	}
}

func TestNonInteractiveGitStillReachesTheSSHAgent(t *testing.T) {
	repo, system := sshRepoWithDefaultSSH(t)
	t.Setenv("SSH_AUTH_SOCK", "/run/agent.sock")
	reachOrigin(t, repo, gitenv.NonInteractive)
	calls := system.calls(t)
	if !strings.Contains(calls, "agent=/run/agent.sock ") || !strings.Contains(calls, policyArguments) {
		t.Fatalf("ssh saw %q, want the socket of the agent and %q", calls, policyArguments)
	}
	for _, option := range []string{"IdentityAgent", "IdentitiesOnly", "PubkeyAuthentication"} {
		if strings.Contains(calls, option) {
			t.Fatalf("ssh saw %q, want nothing that sets the agent aside", calls)
		}
	}
}

func failureSaying(t *testing.T, stderr string) error {
	t.Helper()
	said := filepath.Join(t.TempDir(), "stderr")
	if err := os.WriteFile(said, []byte(stderr), 0o600); err != nil {
		t.Fatal(err)
	}
	gitenvtest.Shim(t, "cat '"+said+"' >&2\nexit 128\n")
	_, err := Git(t.Context(), t.TempDir(), nil, "ls-remote")
	if _, failed := errors.AsType[FailedError](err); !failed {
		t.Fatalf("Git on a failing git = %v, want it to hold a FailedError", err)
	}
	return err
}

func TestAnUnknownHostKeyIsRecognised(t *testing.T) {
	reason := Reason(failureSaying(t, hostKeyRefusal+noRemoteAccess))
	if _, recognised := errors.AsType[HostKeyUnconfirmedError](reason); !recognised {
		t.Fatalf("Reason = %v, want a HostKeyUnconfirmedError", reason)
	}
}

func TestAFailureThatDoesNotProveAQuestionKeepsTheOutputOfGit(t *testing.T) {
	cases := map[string]string{
		"locked key or key not authorised": "git@forge.example: Permission denied (publickey).\n" + noRemoteAccess,
		"unknown host the operator refuses": "No ED25519 host key is known for forge.example and you have requested strict checking.\n" +
			hostKeyRefusal + noRemoteAccess,
		"changed host key": "@    WARNING: REMOTE HOST IDENTIFICATION HAS CHANGED!     @\n" + hostKeyRefusal + noRemoteAccess,
	}
	for name, stderr := range cases {
		t.Run(name, func(t *testing.T) {
			reason := Reason(failureSaying(t, stderr))
			if reason == nil || reason.Error() != strings.TrimSpace(stderr) {
				t.Fatalf("Reason = %v, want the output of git as it is", reason)
			}
		})
	}
}

func TestASilentFailureHasNoReason(t *testing.T) {
	if reason := Reason(failureSaying(t, "")); reason != nil {
		t.Fatalf("Reason = %v, want nil", reason)
	}
}
