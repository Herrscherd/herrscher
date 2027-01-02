package supervisor

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/startupsecret"
)

const (
	gatewayTokenSecret = "gw-token-secret-7f3a"
	announceSecret     = "announce-secret-9c21"
	sessionTokenSecret = "session-token-secret-3d80"
	futureSecret       = "future-secret-5b1e"
)

func ephemeralSession(name string) Session {
	return Session{
		Name: name, ChannelID: "c1", Command: "banyan", Host: "build1",
		Dir: "/srv/work/proj/.herrscher-sessions/inst/" + name,
	}
}

func daemonCredentialSupervisor(t *testing.T) *Supervisor {
	t.Helper()
	s := remoteSupervisor(t)
	s.needs.BridgeEnv = func(string) []string {
		return []string{
			startupsecret.GatewayURLVar + "=https://gateway.example",
			startupsecret.GatewayTokenVar + "=" + gatewayTokenSecret,
			startupsecret.AnnounceKeyVar + "=" + announceSecret,
			"HERRSCHER_CAPABILITIES=sessions",
			"HERRSCHER_FUTURE_SECRET=" + futureSecret,
		}
	}
	s.needs.RemoteEnv = []string{"HERRSCHER_CAPABILITIES"}
	s.needs.SessionToken = func(string) string { return sessionTokenSecret }
	return s
}

func TestRemoteEnvironmentCarriesNoDaemonCredential(t *testing.T) {
	s := daemonCredentialSupervisor(t)
	block := s.remoteEnvBlock(ephemeralSession("s1"), remoteDirForTest)
	for _, secret := range []string{gatewayTokenSecret, announceSecret, sessionTokenSecret, futureSecret, startupsecret.GatewayURLVar, startupsecret.AnnounceKeyVar, envx.SessionTokenVar} {
		if strings.Contains(block, secret) {
			t.Fatalf("remote environment carries %q: %s", secret, block)
		}
	}
	if !strings.Contains(block, "HERRSCHER_CAPABILITIES") {
		t.Fatalf("harmless variables must still reach the far side: %s", block)
	}
}

func TestRemoteCommandLineCarriesNoDaemonCredential(t *testing.T) {
	s := daemonCredentialSupervisor(t)
	cmd, err := s.bridgeCommand(context.Background(), ephemeralSession("s1"))
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(cmd.Args, " ")
	for _, secret := range []string{gatewayTokenSecret, announceSecret, sessionTokenSecret} {
		if strings.Contains(joined, secret) {
			t.Fatalf("the command line carries %q, visible to ps on the host: %s", secret, joined)
		}
	}
}

func TestRemoteSSHNeverForwardsAgentOrX11(t *testing.T) {
	s := daemonCredentialSupervisor(t)
	cmd, err := s.bridgeCommand(context.Background(), ephemeralSession("s1"))
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(cmd.Args, " ")
	for _, want := range []string{"ForwardAgent=no", "ForwardX11=no"} {
		if !strings.Contains(joined, want) {
			t.Fatalf("ssh must not forward the operator's %s: %s", want, joined)
		}
	}
}

func fakeSSH(t *testing.T, bridgeBody string) string {
	t.Helper()
	dir := t.TempDir()
	calls := filepath.Join(dir, "calls.log")
	body := "#!/bin/sh\nif [ \"$1\" = -V ]; then echo 'OpenSSH_9.9p1' >&2; exit 0; fi\nprintf '%s\\n' \"$*\" >> '" + calls + "'\ncase \"$*\" in\n*\"'bridge'\"*) " + bridgeBody + " ;;\nesac\n"
	if err := os.WriteFile(filepath.Join(dir, "ssh"), []byte(body), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	return calls
}

func readCalls(t *testing.T, calls string) []string {
	t.Helper()
	data, err := os.ReadFile(calls)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatal(err)
	}
	return strings.Split(strings.TrimSpace(string(data)), "\n")
}

func waitForCall(t *testing.T, calls, marker string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		for _, c := range readCalls(t, calls) {
			if strings.Contains(c, marker) {
				return
			}
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("no ssh call mentions %q", marker)
}

func TestRemoteRunClearsItsSocketsWhenItEnds(t *testing.T) {
	calls := fakeSSH(t, "exit 0")
	s := remoteSupervisor(t)
	s.runBridgeCommand(context.Background(), ephemeralSession("s1"))
	got := readCalls(t, calls)
	if len(got) != 3 {
		t.Fatalf("want prepare, bridge, cleanup; got %d calls: %v", len(got), got)
	}
	if !strings.Contains(got[1], "'bridge'") || strings.Contains(got[2], "'bridge'") || !strings.Contains(got[2], "for f") {
		t.Fatalf("cleanup must follow the bridge run: %v", got)
	}
	for _, sock := range []string{"herrscher-control-inst.s1.sock", "herrscher-command-inst.s1.sock"} {
		if !strings.Contains(got[2], sock) {
			t.Fatalf("cleanup does not remove %s: %s", sock, got[2])
		}
	}
}

func TestRemoteRunClearsItsSocketsWhenItFails(t *testing.T) {
	calls := fakeSSH(t, "exit 255")
	s := remoteSupervisor(t)
	s.runBridgeCommand(context.Background(), ephemeralSession("s1"))
	got := readCalls(t, calls)
	if len(got) != 3 || !strings.Contains(got[2], "for f") {
		t.Fatalf("a failed run must still be cleaned up: %v", got)
	}
}

func TestStoppingARemoteRunStillClearsItsSockets(t *testing.T) {
	calls := fakeSSH(t, "exec sleep 30")
	s := remoteSupervisor(t)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		s.runBridgeCommand(ctx, ephemeralSession("s1"))
		close(done)
	}()
	waitForCall(t, calls, "'bridge'")
	cancel()
	select {
	case <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("the stopped run did not return")
	}
	got := readCalls(t, calls)
	last := got[len(got)-1]
	if !strings.Contains(last, "for f") || !strings.Contains(last, "herrscher-control-inst.s1.sock") {
		t.Fatalf("stopping must clear the sockets: %v", got)
	}
}

func TestEachRemoteLaunchGetsItsOwnRunnerAndItsOwnSockets(t *testing.T) {
	calls := fakeSSH(t, "exit 0")
	s := remoteSupervisor(t)
	s.runBridgeCommand(context.Background(), ephemeralSession("s1"))
	s.runBridgeCommand(context.Background(), ephemeralSession("s2"))
	got := readCalls(t, calls)
	if len(got) != 6 {
		t.Fatalf("two launches must make two runs, each prepared and cleared: %v", got)
	}
	if !strings.Contains(got[1], "inst.s1.sock") || !strings.Contains(got[4], "inst.s2.sock") {
		t.Fatalf("each run must bind its own session's sockets: %v", got)
	}
	if strings.Contains(got[2], "inst.s2.sock") || strings.Contains(got[5], "inst.s1.sock") {
		t.Fatalf("a cleanup must never touch another session's sockets: %v", got)
	}
}
