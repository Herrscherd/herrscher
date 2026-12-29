package host

import (
	"context"
	"errors"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func operatorReg(t *testing.T, ran *[]string) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	local := func(name string) func(context.Context, command.Input) (contracts.Result, error) {
		return func(context.Context, command.Input) (contracts.Result, error) {
			*ran = append(*ran, name)
			return contracts.DataResult("local " + name), nil
		}
	}
	nodes := []command.TreeNode{
		command.Family(
			mustName(t, "session"), contracts.RoleOperator,
			command.Leaf(mustName(t, "close"), contracts.EffectWrite, local("close")).Param("name", "session name", true).Param("force", "kill it", false),
			command.Leaf(mustName(t, "seed"), contracts.EffectWrite, local("seed")).Param("name", "session name", true).Param("task", "opening task", true).Daemon(command.DaemonNone),
		).Daemon(command.DaemonIfRunning),
		command.Family(mustName(t, "host"), contracts.RoleOperator, command.Leaf(mustName(t, "add"), contracts.EffectWrite, local("host add")).Param("name", "host name", true)).Daemon(command.DaemonIfRunning),
		command.Family(mustName(t, "approve"), contracts.RoleOperator, command.Leaf(mustName(t, "list"), contracts.EffectRead, local("approve list"))).Daemon(command.DaemonIfRunning),
		command.Family(mustName(t, "memory"), contracts.RoleOperator, command.Leaf(mustName(t, "record"), contracts.EffectWrite, local("record")).Param("key", "node key", true)).Daemon(command.DaemonNone),
	}
	for _, node := range nodes {
		if err := reg.Mount(command.Native(), node); err != nil {
			t.Fatalf("Mount: %v", err)
		}
	}
	return reg
}

func TestASessionVerbIsDecidedByTheRunningDaemon(t *testing.T) {
	var ran []string
	var sent []string
	reg := operatorReg(t, &ran)
	forwardDaemonOwnedCommands(reg, testRuntime(t), "inst", func(_ context.Context, path string, argv []string) (string, bool, error) {
		sent = argv
		if path == "" {
			t.Error("the forward got no socket path")
		}
		return "daemon closed it", true, nil
	}, false)

	out, err := dispatchText(context.Background(), reg, []string{"session", "close", "--name", "main", "--force"})
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if out != "daemon closed it" {
		t.Fatalf("out = %q, want the daemon's own reply", out)
	}
	if len(ran) != 0 {
		t.Fatalf("ran locally: %v, want the daemon to decide", ran)
	}
	if got := strings.Join(sent, " "); got != "session close --name main --force" {
		t.Fatalf("argv = %q, want the invocation rebuilt as typed", got)
	}
}

func TestAHostVerbIsDecidedByTheRunningDaemon(t *testing.T) {
	var ran []string
	var sent []string
	reg := operatorReg(t, &ran)
	forwardDaemonOwnedCommands(reg, testRuntime(t), "inst", func(_ context.Context, _ string, argv []string) (string, bool, error) {
		sent = argv
		return "registered build1", true, nil
	}, false)

	out, err := dispatchText(context.Background(), reg, []string{"host", "add", "--name", "build1"})
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if out != "registered build1" || len(ran) != 0 {
		t.Fatalf("out = %q ran = %v, want the daemon to decide", out, ran)
	}
	if got := strings.Join(sent, " "); got != "host add --name build1" {
		t.Fatalf("argv = %q, want the invocation rebuilt as typed", got)
	}
}

func TestWithNoDaemonListeningTheCommandStillRuns(t *testing.T) {
	var ran []string
	reg := operatorReg(t, &ran)
	var forwards int
	forwardDaemonOwnedCommands(reg, testRuntime(t), "inst", func(context.Context, string, []string) (string, bool, error) {
		forwards++
		return "", false, nil
	}, false)

	out, err := dispatchText(context.Background(), reg, []string{"session", "close", "--name", "main"})
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if forwards != 1 {
		t.Fatalf("forwards = %d, want the daemon asked once before the fallback", forwards)
	}
	if out != "local close" || len(ran) != 1 {
		t.Fatalf("out = %q ran = %v, want the local fallback", out, ran)
	}
}

func TestApproveAskWithNoDaemonFailsFastInsteadOfWaiting(t *testing.T) {
	reg := cli.NewRegistry(clitext.NewMessages())
	mountApproveForTest(t, reg)
	forwardDaemonOwnedCommands(reg, testRuntime(t), "inst", func(context.Context, string, []string) (string, bool, error) {
		return "", false, nil
	}, false)

	_, err := reg.Dispatch(context.Background(), []string{"approve", "ask", "--session", "s1", "--tool", "Bash"})
	if err == nil {
		t.Fatal("want an error naming the daemon that is not there")
	}
	if !strings.Contains(err.Error(), "daemon") {
		t.Fatalf("err = %v, want the missing daemon named", err)
	}
}

func TestOtherApproveVerbsStillFallBackLocallyWithoutADaemon(t *testing.T) {
	var ran []string
	reg := operatorReg(t, &ran)
	var forwards int
	forwardDaemonOwnedCommands(reg, testRuntime(t), "inst", func(context.Context, string, []string) (string, bool, error) {
		forwards++
		return "", false, nil
	}, false)

	out, err := dispatchText(context.Background(), reg, []string{"approve", "list"})
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if forwards != 1 {
		t.Fatalf("forwards = %d, want the daemon asked once before the fallback", forwards)
	}
	if out != "local approve list" {
		t.Fatalf("out = %q, want the other approve verbs to still fall back", out)
	}
}

func TestADaemonFailureIsNotRetriedLocally(t *testing.T) {
	var ran []string
	reg := operatorReg(t, &ran)
	forwardDaemonOwnedCommands(reg, testRuntime(t), "inst", func(context.Context, string, []string) (string, bool, error) {
		return "", true, errors.New("no session \"gone\"")
	}, false)

	if _, err := reg.Dispatch(context.Background(), []string{"session", "close", "--name", "gone"}); err == nil {
		t.Fatal("want the daemon's error")
	}
	if len(ran) != 0 {
		t.Fatalf("ran locally: %v, want the daemon's refusal to stand", ran)
	}
}

func TestSeedAndOtherNamespacesAreLeftAlone(t *testing.T) {
	var ran []string
	reg := operatorReg(t, &ran)
	forwardDaemonOwnedCommands(reg, testRuntime(t), "inst", func(context.Context, string, []string) (string, bool, error) {
		t.Error("this command must not be forwarded here")
		return "", true, nil
	}, false)

	for _, argv := range [][]string{
		{"session", "seed", "--name", "main", "--task", "go"},
		{"memory", "record", "--key", "k"},
	} {
		if _, err := reg.Dispatch(context.Background(), argv); err != nil {
			t.Fatalf("Dispatch %v: %v", argv, err)
		}
	}
	if len(ran) != 2 {
		t.Fatalf("ran = %v, want both run locally", ran)
	}
}

func TestTheWholeInvocationSurvivesTheTrip(t *testing.T) {
	var sent []string
	reg := cli.NewRegistry(clitext.NewMessages())
	create := command.Leaf(mustName(t, "create"), contracts.EffectWrite, func(context.Context, command.Input) (contracts.Result, error) { return contracts.Result{}, nil }).
		Param("name", "session name", true).
		ValueParam("model", "model id", false)
	if err := reg.Mount(command.Native(), command.Family(mustName(t, "session"), contracts.RoleOperator, create).Daemon(command.DaemonIfRunning)); err != nil {
		t.Fatalf("Mount: %v", err)
	}
	forwardDaemonOwnedCommands(reg, testRuntime(t), "inst", func(_ context.Context, _ string, argv []string) (string, bool, error) {
		sent = argv
		return "ok", true, nil
	}, false)

	if _, err := reg.Dispatch(context.Background(),
		[]string{"session", "create", "--json", "--name", "x", "--model", "opal", "extra"}); err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	got := strings.Join(sent, " ")
	if !strings.Contains(got, "--model opal") || !strings.Contains(got, "extra") || !strings.HasSuffix(got, "--json") {
		t.Fatalf("argv = %q, want the value, the remainder and --json all carried", got)
	}
}
