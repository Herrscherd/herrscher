package supervisor

import (
	"bufio"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/envx"
	"github.com/Herrscherd/herrscher/core/internal/control"
	"github.com/Herrscherd/herrscher/core/internal/runner"
)

func remoteSupervisor(t *testing.T) *Supervisor {
	t.Helper()
	s := New(context.Background(), Needs{
		Bin:           "/usr/local/bin/herrscher",
		Layout:        testLayout(t),
		InstanceID:    "inst",
		CommandSocket: func(session string) string { return "/tmp/herrscher-command-inst-s-" + session + ".sock" },
		Hosts: func(name string) (Placement, bool) {
			if name == "build1" {
				return Placement{SSH: "me@build1", Bin: "/home/me/.herrscher/bin/herrscher"}, true
			}
			return Placement{}, false
		},
	})
	s.remoteDirOf = func(context.Context, runner.SSH) (string, error) { return remoteDirForTest, nil }
	s.verifyBinary = func(context.Context, runner.SSH, string, string) error { return nil }
	return s
}

const remoteDirForTest = "/tmp/herrscher-1000"

func TestRemoteBridgeRunsOverSSHWithTheRemoteBinary(t *testing.T) {
	s := remoteSupervisor(t)
	cmd, err := s.bridgeCommand(context.Background(), Session{
		Name: "s1", ChannelID: "c1", Command: "banyan", Host: "build1", Dir: "/srv/work/proj/.herrscher-sessions/inst/s1",
	})
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Args[0] != "ssh" {
		t.Fatalf("argv[0] = %q", cmd.Args[0])
	}
	joined := strings.Join(cmd.Args, " ")
	script := cmd.Args[len(cmd.Args)-1]
	if !strings.Contains(script, "cd '/srv/work/proj/.herrscher-sessions/inst/s1'") {
		t.Fatalf("script does not cd into the remote worktree: %s", script)
	}
	if !strings.Contains(script, "'/home/me/.herrscher/bin/herrscher' 'bridge'") {
		t.Fatalf("script does not run the remote binary: %s", script)
	}
	if !strings.Contains(script, "'--env-stdin'") {
		t.Fatalf("a remote bridge must be told to read its environment from stdin: %s", script)
	}
	if !strings.Contains(script, "'--hub-socket' '/tmp/herrscher-1000/herrscher-control-inst.s1.sock'") {
		t.Fatalf("hub socket is not the remote path: %s", script)
	}
	if !strings.Contains(joined, "-R /tmp/herrscher-1000/herrscher-control-inst.s1.sock:") {
		t.Fatalf("the control socket is not forwarded: %s", joined)
	}
	if !strings.Contains(joined, "-R /tmp/herrscher-1000/herrscher-command-inst.s1.sock:/tmp/herrscher-command-inst-s-s1.sock") {
		t.Fatalf("the command socket is not forwarded: %s", joined)
	}
	if !strings.Contains(joined, "ExitOnForwardFailure=yes") {
		t.Fatalf("a failed forward would not kill the launch: %s", joined)
	}
	if !strings.Contains(joined, "ControlMaster=no") || !strings.Contains(joined, "ControlPath=none") {
		t.Fatalf("the launch joins a multiplexed connection, whose forwards outlive the run: %s", joined)
	}
	if cmd.Dir != "" {
		t.Fatalf("Dir = %q, want empty", cmd.Dir)
	}
}

func TestRemoteBridgeArgvNeverCarriesTheGatewayToken(t *testing.T) {
	s := remoteSupervisor(t)
	s.needs.BridgeEnv = func(string) []string {
		return []string{gatewayURLVar + "=https://gw", gatewayTokenVar + "=" + secretToken}
	}
	cmd, err := s.bridgeCommand(context.Background(), Session{Name: "s1", ChannelID: "c1", Command: "banyan", Host: "build1", Dir: "/srv/work/s1"})
	if err != nil {
		t.Fatal(err)
	}
	joined := strings.Join(cmd.Args, " ")
	for _, secret := range []string{secretToken, gatewayTokenVar, gatewayURLVar} {
		if strings.Contains(joined, secret) {
			t.Fatalf("argv exposes %q: %s", secret, joined)
		}
	}
}

func TestRemoteBridgeSendsItsEnvironmentOnStdin(t *testing.T) {
	s := remoteSupervisor(t)
	s.needs.BridgeEnv = func(string) []string {
		return []string{gatewayURLVar + "=https://gw", gatewayTokenVar + "=" + secretToken}
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cmd, err := s.bridgeCommand(ctx, Session{Name: "s1", ChannelID: "c1", Command: "banyan", Host: "build1", Dir: "/srv/work/s1"})
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Stdin == nil {
		t.Fatal("no stdin: the remote bridge would start without its credentials")
	}
	block := readEnvBlock(t, bufio.NewReader(cmd.Stdin))
	if strings.Contains(block, gatewayTokenVar) || strings.Contains(block, secretToken) {
		t.Fatalf("stdin block carries the gateway credential to the far side: %q", block)
	}
	if !strings.HasSuffix(block, "\n\n") {
		t.Fatalf("the block is not terminated by a blank line: %q", block)
	}
	if !strings.Contains(block, "HERRSCHER_INSTANCE_ID=inst\n") {
		t.Fatalf("stdin block misses the instance id: %q", block)
	}
	if !strings.Contains(block, "TMPDIR=/tmp\n") {
		t.Fatalf("stdin block misses TMPDIR: %q", block)
	}
	if !strings.Contains(block, envx.CommandSocketVar+"=/tmp/herrscher-1000/herrscher-command-inst.s1.sock\n") {
		t.Fatalf("stdin block misses the command socket path: %q", block)
	}
	if !strings.Contains(block, envx.SessionVar+"=s1\n") {
		t.Fatalf("stdin block misses the session name: %q", block)
	}
}

func TestTwoSessionsOnOneHostGetDistinctCommandSockets(t *testing.T) {
	s := remoteSupervisor(t)
	for _, name := range []string{"s1", "s2"} {
		cmd, err := s.bridgeCommand(context.Background(), Session{Name: name, ChannelID: "c", Command: "banyan", Host: "build1", Dir: "/srv/work/" + name})
		if err != nil {
			t.Fatal(err)
		}
		joined := strings.Join(cmd.Args, " ")
		want := "-R " + control.RemoteCommandSocketPath(remoteDirForTest, "inst", name) + ":/tmp/herrscher-command-inst-s-" + name + ".sock"
		if !strings.Contains(joined, want) {
			t.Fatalf("session %s does not forward its own command socket back to this daemon: %s", name, joined)
		}
	}
	if control.RemoteCommandSocketPath(remoteDirForTest, "inst", "s1") == control.RemoteCommandSocketPath(remoteDirForTest, "inst", "s2") {
		t.Fatal("two sessions share one remote command socket path")
	}
}

func TestARemoteSessionWithoutARunDirRefusesBeforeSSH(t *testing.T) {
	s := remoteSupervisor(t)
	s.remoteDirOf = func(context.Context, runner.SSH) (string, error) {
		t.Fatal("the remote runtime dir was probed, so ssh would run")
		return "", nil
	}
	_, err := s.bridgeCommand(context.Background(), Session{Name: "s1", ChannelID: "c1", Command: "banyan", Host: "build1"})
	if !errors.Is(err, ErrNoRemoteRunDir) {
		t.Fatalf("err = %v, want ErrNoRemoteRunDir", err)
	}
}

func TestAnUnknownHostRefusesRatherThanRunHere(t *testing.T) {
	s := remoteSupervisor(t)
	_, err := s.bridgeCommand(context.Background(), Session{Name: "s1", ChannelID: "c1", Command: "banyan", Host: "ghost"})
	if err == nil {
		t.Fatal("want a refusal")
	}
	if !strings.Contains(err.Error(), "ghost") {
		t.Fatalf("the refusal does not name the host: %v", err)
	}
}

func TestALocalSessionIsUnchanged(t *testing.T) {
	s := remoteSupervisor(t)
	cmd, err := s.bridgeCommand(context.Background(), Session{Name: "s1", ChannelID: "c1", Command: "banyan", Dir: "/here"})
	if err != nil {
		t.Fatal(err)
	}
	if cmd.Args[0] == "ssh" {
		t.Fatalf("a local session went over ssh: %v", cmd.Args)
	}
	if cmd.Dir != "/here" {
		t.Fatalf("Dir = %q", cmd.Dir)
	}
	if cmd.Stdin != nil {
		t.Fatal("a local bridge must keep reading nothing on stdin")
	}
}
