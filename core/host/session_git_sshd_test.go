package host

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/gitenv"
	"github.com/Herrscherd/herrscher/core/gitenv/gitenvtest"
	"github.com/Herrscherd/herrscher/core/internal/checkout"
	"github.com/Herrscherd/herrscher/core/internal/shellquote"
)

func installSSHTrustingOnly(t *testing.T, knownHosts string) string {
	t.Helper()
	ssh, err := exec.LookPath("ssh")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	config, calls := filepath.Join(dir, "config"), filepath.Join(dir, "calls.log")
	settings := fmt.Sprintf("UserKnownHostsFile %q\nGlobalKnownHostsFile %s\nIdentityFile none\n", knownHosts, os.DevNull)
	if err := os.WriteFile(config, []byte(settings), 0o600); err != nil {
		t.Fatal(err)
	}
	script := fmt.Sprintf("#!/bin/sh\necho \"$*\" >> %s\nexec %s \"$@\"\n", shellquote.Quote(calls), shellquote.Join([]string{ssh, "-F", config}))
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return calls
}

func TestE2ENonInteractivePushLogsInThroughTheUnlockedAgent(t *testing.T) {
	server := startTestSSHD(t)
	gitenvtest.WithoutChosenSSH(t)
	_, pinned := pinFor(t, server.target(t))
	calls := installSSHTrustingOnly(t, pinned)
	remote := filepath.Join(t.TempDir(), "remote.git")
	gitenvtest.Git(t, server.home, "init", "-q", "--bare", remote)
	repo := gitenvtest.NewRepo(t, "main")
	gitenvtest.Git(t, repo, "remote", "add", checkout.OriginRemote, server.target(t)+remote)
	push := func() error {
		_, err := checkout.Git(t.Context(), repo, []string{gitenv.NonInteractive}, "push", checkout.OriginRemote, "HEAD:refs/heads/main")
		return err
	}
	if err := push(); err != nil {
		t.Fatalf("an unlocked agent must open the remote, got %v: %v", err, checkout.Reason(err))
	}
	if pushed, head := gitenvtest.Git(t, remote, "rev-parse", "main"), gitenvtest.Git(t, repo, "rev-parse", "HEAD"); pushed != head {
		t.Fatalf("the remote holds %s, want %s", pushed, head)
	}
	if seen, err := os.ReadFile(calls); err != nil || !strings.Contains(string(seen), "BatchMode=yes") {
		t.Fatalf("ssh saw %q (%v), want the policy", seen, err)
	}
	t.Setenv("SSH_AUTH_SOCK", "")
	if err := push(); err == nil {
		t.Fatal("the push must need the agent for the test to mean anything")
	}
}
