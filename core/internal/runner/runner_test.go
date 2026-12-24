package runner

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/shellquote"
)

func TestLocalRunsInPlace(t *testing.T) {
	repo := newTestRepo(t)
	cmd := Local{}.Command(context.Background(), repo, "git", "status")
	if cmd.Dir != repo {
		t.Fatalf("Dir = %q", cmd.Dir)
	}
	if got := strings.Join(cmd.Args, " "); got != "git status" {
		t.Fatalf("argv = %q", got)
	}
	overrides := gitConfigOverrides(cmd.Env)
	want := map[string]string{
		"core.fsmonitor":          "false",
		"protocol.ext.allow":      "never",
		"submodule.recurse":       "false",
		"fetch.recurseSubmodules": "false",
		"push.recurseSubmodules":  "false",
		"core.hooksPath":          "/dev/null",
	}
	for key, value := range want {
		if got, ok := overrides[key]; !ok || got != value {
			t.Fatalf("override %s = %q (set %v), want %q: %v", key, got, ok, value, cmd.Env)
		}
	}
	if len(overrides) != len(want) {
		t.Fatalf("overrides = %v, want exactly %v", overrides, want)
	}
	if got := (Local{}).Describe(); got != "local" {
		t.Fatalf("Describe = %q", got)
	}
}

func gitConfigOverrides(env []string) map[string]string {
	count, err := strconv.Atoi(envValue(env, "GIT_CONFIG_COUNT"))
	if err != nil {
		return nil
	}
	overrides := make(map[string]string, count)
	for position := range count {
		key := envValue(env, fmt.Sprintf("GIT_CONFIG_KEY_%d", position))
		overrides[key] = envValue(env, fmt.Sprintf("GIT_CONFIG_VALUE_%d", position))
	}
	return overrides
}

func envValue(env []string, name string) string {
	for _, entry := range env {
		if value, ok := strings.CutPrefix(entry, name+"="); ok {
			return value
		}
	}
	return ""
}

func TestSSHBuildsACdAndExecScript(t *testing.T) {
	s := SSH{Version: testVersion(), Target: "me@build1"}
	cmd := s.Command(context.Background(), "/srv/work/proj", "herrscher", "worktree", "create")
	args := cmd.Args
	if args[0] != "ssh" {
		t.Fatalf("argv[0] = %q, want ssh", args[0])
	}
	script := args[len(args)-1]
	want := `cd '/srv/work/proj' && exec 'herrscher' 'worktree' 'create'`
	if script != want {
		t.Fatalf("script = %s, want %s", script, want)
	}
	if args[len(args)-2] != "me@build1" {
		t.Fatalf("target = %q", args[len(args)-2])
	}
	if cmd.Dir != "" {
		t.Fatalf("Dir = %q, want empty", cmd.Dir)
	}
}

func TestSSHWithoutDirJustExecs(t *testing.T) {
	cmd := SSH{Version: testVersion(), Target: "me@build1"}.Command(context.Background(), "", "uname", "-sm")
	if got := cmd.Args[len(cmd.Args)-1]; got != `exec 'uname' '-sm'` {
		t.Fatalf("script = %s", got)
	}
}

func TestSSHAlwaysRefusesAFailedForward(t *testing.T) {
	cmd := SSH{Version: testVersion(), Target: "me@build1"}.Command(context.Background(), "", "true")
	joined := strings.Join(cmd.Args, " ")
	if !strings.Contains(joined, "ExitOnForwardFailure=yes") {
		t.Fatalf("missing ExitOnForwardFailure: %v", cmd.Args)
	}
	if !strings.Contains(joined, "BatchMode=yes") {
		t.Fatalf("missing BatchMode: %v", cmd.Args)
	}
}

func TestSSHCarriesForwards(t *testing.T) {
	s := SSH{Version: testVersion(), Target: "me@build1", Forwards: []Forward{
		{Remote: "/tmp/hs-control.sock", Local: "/tmp/local.sock"},
	}}
	got := strings.Join(s.Command(context.Background(), "", "true").Args, " ")
	if !strings.Contains(got, "-R /tmp/hs-control.sock:/tmp/local.sock") {
		t.Fatalf("missing forward: %s", got)
	}
}

func TestServerAliveOptionsApplyOnlyToShortCommands(t *testing.T) {
	short := SSH{Version: testVersion(), Target: "me@build1", ControlPath: "/run/user/1000/herrscher/cm/build1"}
	long := short.OwnConnection()
	shortArgs := strings.Join(short.Command(context.Background(), "", "true").Args, " ")
	longArgs := strings.Join(long.Command(context.Background(), "", "true").Args, " ")
	if !strings.Contains(shortArgs, "ServerAliveInterval=15") || !strings.Contains(shortArgs, "ServerAliveCountMax=3") {
		t.Fatalf("a short command has no keepalive: %s", shortArgs)
	}
	if strings.Contains(longArgs, "ServerAlive") {
		t.Fatalf("the long bridge connection drops on a keepalive it should not have: %s", longArgs)
	}
}

func TestOwnConnectionForwardsThroughAConnectionOfItsOwn(t *testing.T) {
	s := SSH{Version: testVersion(), Target: "me@build1", ControlPath: "/run/user/1000/herrscher/cm/build1", Forwards: []Forward{
		{Remote: "/tmp/hs-control.sock", Local: "/tmp/local.sock"},
	}}
	got := strings.Join(s.OwnConnection().Command(context.Background(), "", "true").Args, " ")
	if !strings.Contains(got, "ControlPath=none") || strings.Contains(got, "ControlPersist") {
		t.Fatalf("the forwarding launch joins a shared connection: %s", got)
	}
	if !strings.Contains(got, "-R /tmp/hs-control.sock:/tmp/local.sock") {
		t.Fatalf("missing forward: %s", got)
	}
	if s.ControlPath == "" {
		t.Fatal("OwnConnection changed the receiver")
	}
}

func TestClearForwardsRemovesTheRemoteSockets(t *testing.T) {
	s := SSH{Version: testVersion(), Target: "me@build1", Forwards: []Forward{
		{Remote: "/tmp/a.sock", Local: "/tmp/x"},
		{Remote: "/tmp/b.sock", Local: "/tmp/y"},
	}}
	cmd := s.ClearForwards(context.Background())
	script := cmd.Args[len(cmd.Args)-1]
	want := `exec 'sh' '-c' ` + shellquote.Quote(clearSocketsScript) + ` 'sh' '/tmp/a.sock' '/tmp/b.sock'`
	if script != want {
		t.Fatalf("script = %s, want %s", script, want)
	}
	if strings.Contains(strings.Join(cmd.Args, " "), "-R ") {
		t.Fatalf("cleanup must carry no forward: %v", cmd.Args)
	}
}

func TestClearForwardsIsNilWithoutForwards(t *testing.T) {
	if cmd := (SSH{Version: testVersion(), Target: "me@build1"}).ClearForwards(context.Background()); cmd != nil {
		t.Fatalf("want nil, got %v", cmd.Args)
	}
}

func TestSSHCopyUsesScp(t *testing.T) {
	cmd := SSH{Version: testVersion(), Target: "me@build1"}.Copy(context.Background(), "/tmp/herrscher", "/home/me/.herrscher/bin/herrscher")
	if cmd.Args[0] != "scp" {
		t.Fatalf("argv[0] = %q", cmd.Args[0])
	}
	if got := cmd.Args[len(cmd.Args)-1]; got != "me@build1:/home/me/.herrscher/bin/herrscher" {
		t.Fatalf("dst = %q", got)
	}
}

func TestSSHCopyTakesAnSSHURITargetAsScpArguments(t *testing.T) {
	cases := []struct {
		name, target, port, endpoint string
	}{
		{name: "with a port", target: "ssh://me@build1:2222", port: "2222", endpoint: "me@build1:/home/me/bin"},
		{name: "with an IPv6 address", target: "ssh://me@[2001:db8::1]:2222", port: "2222", endpoint: "me@[2001:db8::1]:/home/me/bin"},
		{name: "without a port", target: "ssh://me@build1", endpoint: "me@build1:/home/me/bin"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := SSH{Version: testVersion(), Target: tc.target}.Copy(context.Background(), "/tmp/herrscher", "/home/me/bin")
			if cmd.Err != nil {
				t.Fatalf("Copy refused %q: %v", tc.target, cmd.Err)
			}
			if got := cmd.Args[len(cmd.Args)-1]; got != tc.endpoint {
				t.Fatalf("dst = %q, want %q", got, tc.endpoint)
			}
			if got := portArgument(cmd.Args); got != tc.port {
				t.Fatalf("port argument = %q, want %q: %v", got, tc.port, cmd.Args)
			}
		})
	}
}

func portArgument(argv []string) string {
	for i, arg := range argv {
		if arg == "--" {
			return ""
		}
		if arg == "-P" && i+1 < len(argv) {
			return argv[i+1]
		}
	}
	return ""
}

func TestSSHPlacesTheTargetAfterOptionTerminator(t *testing.T) {
	cmd := SSH{Version: testVersion(), Target: "me@build1"}.Command(context.Background(), "", "true")
	if got := cmd.Args[len(cmd.Args)-3]; got != "--" {
		t.Fatalf("argv before the target = %q, want --: %v", got, cmd.Args)
	}
}

func TestCheckTargetRefusesATargetThatReadsAsAnOption(t *testing.T) {
	if err := CheckTarget("-oProxyCommand=sh"); !errors.Is(err, ErrTargetDash) {
		t.Fatalf("CheckTarget = %v, want ErrTargetDash", err)
	}
	if err := CheckTarget("me@build1"); err != nil {
		t.Fatalf("CheckTarget of a plain host = %v", err)
	}
}

func TestCheckTargetRefusesAnEmptyTarget(t *testing.T) {
	if err := CheckTarget(""); !errors.Is(err, ErrEmptyTarget) {
		t.Fatalf("CheckTarget(\"\") = %v, want ErrEmptyTarget", err)
	}
}

func TestEveryBuilderRefusesAnEmptyTarget(t *testing.T) {
	empty := SSH{Version: testVersion(), Target: "", Forwards: []Forward{{Remote: "/run/user/1000/herrscher/s.sock", Local: "/tmp/l.sock"}}}
	builders := map[string]*exec.Cmd{
		"Command":       empty.Command(t.Context(), "", "true"),
		"ClearForwards": empty.ClearForwards(t.Context()),
		"Copy":          empty.Copy(t.Context(), "src", "/dst"),
	}
	for name, cmd := range builders {
		if cmd == nil {
			t.Fatalf("%s returned no command", name)
		}
		if err := cmd.Start(); !errors.Is(err, ErrEmptyTarget) {
			t.Fatalf("%s.Start() = %v, want ErrEmptyTarget before any process runs", name, err)
		}
	}
}

func TestEveryBuilderRefusesAnOptionShapedTarget(t *testing.T) {
	bad := SSH{Version: testVersion(), Target: "-oProxyCommand=sh", Forwards: []Forward{{Remote: "/run/user/1000/herrscher/s.sock", Local: "/tmp/l.sock"}}}
	builders := map[string]*exec.Cmd{
		"Command":       bad.Command(t.Context(), "", "true"),
		"ClearForwards": bad.ClearForwards(t.Context()),
		"Copy":          bad.Copy(t.Context(), "src", "/dst"),
	}
	for name, cmd := range builders {
		if cmd == nil {
			t.Fatalf("%s returned no command", name)
		}
		if err := cmd.Start(); !errors.Is(err, ErrTargetDash) {
			t.Fatalf("%s.Start() = %v, want ErrTargetDash before any process runs", name, err)
		}
	}
}

func TestSSHNeverForwardsTheAgentOrX11(t *testing.T) {
	s := SSH{Version: testVersion(), Target: "me@build1", Forwards: []Forward{{Remote: "/tmp/a.sock", Local: "/tmp/x"}}}
	ctx := context.Background()
	for name, cmd := range map[string]*exec.Cmd{
		"command": s.Command(ctx, "", "true"),
		"copy":    s.Copy(ctx, "/tmp/x", "/tmp/y"),
		"clear":   s.ClearForwards(ctx),
	} {
		joined := strings.Join(cmd.Args, " ")
		for _, want := range []string{"ForwardAgent=no", "ForwardX11=no"} {
			if !strings.Contains(joined, want) {
				t.Fatalf("%s must carry %s: %s", name, want, joined)
			}
		}
		for _, banned := range []string{" -A ", " -X ", "ForwardAgent=yes", "ForwardX11=yes"} {
			if strings.Contains(joined, banned) {
				t.Fatalf("%s forwards the operator's agent or display (%s): %s", name, banned, joined)
			}
		}
	}
}
