package runner

import (
	"slices"
	"strings"
	"testing"
)

func TestTerminalOpensItsOwnConnectionOnATerminal(t *testing.T) {
	transport := SSH{Version: testVersion(), Target: "me@build1", ControlPath: "/run/hs/ctl", KnownHosts: "/state/known", longLived: true}
	args := transport.Terminal(t.Context(), "/hs", "account", "add").Args
	if tail := args[len(args)-4:]; !slices.Equal(tail, []string{"-t", "--", "me@build1", "exec '/hs' 'account' 'add'"}) {
		t.Fatalf("argv ends with %q", tail)
	}
	said := strings.Join(args, " ")
	for _, wanted := range []string{"ControlMaster=no", "ControlPath=none", "ServerAliveInterval=15", "ServerAliveCountMax=3", "StrictHostKeyChecking=yes", "ForwardAgent=no"} {
		if !strings.Contains(said, wanted) {
			t.Errorf("argv lacks %s: %s", wanted, said)
		}
	}
	if strings.Contains(said, "/run/hs/ctl") {
		t.Errorf("argv shares the connection of the sessions: %s", said)
	}
}

func TestTerminalRefusesAnOptionShapedTarget(t *testing.T) {
	if err := (SSH{Version: testVersion(), Target: "-oProxyCommand=x"}).Terminal(t.Context(), "true").Err; err == nil {
		t.Fatal("a target that reads as an option must be refused")
	}
}
