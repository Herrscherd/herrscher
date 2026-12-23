package host

import (
	"context"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func operatorReg(t *testing.T, ran *[]string) *cli.Registry {
	t.Helper()
	reg := cli.NewRegistry(clitext.NewMessages())
	local := func(name string) func(context.Context, contracts.Input) (contracts.Result, error) {
		return func(context.Context, contracts.Input) (contracts.Result, error) {
			*ran = append(*ran, name)
			return contracts.DataResult("local " + name), nil
		}
	}
	cmds := []contracts.Cmd{
		mustCmd(contracts.New("session", "close").Param("name", "session name", true).
			Param("force", "kill it", false).Do(local("close"))),
		mustCmd(contracts.New("session", "seed").Param("name", "session name", true).
			Param("task", "opening task", true).Do(local("seed"))),
		mustCmd(contracts.New("host", "add").Param("name", "host name", true).Do(local("host add"))),
		mustCmd(contracts.New("approve", "list").Do(local("approve list"))),
		mustCmd(contracts.New("memory", "record").Param("key", "node key", true).Do(local("record"))),
	}
	for index := range cmds {
		if err := reg.Add(cmds[index]); err != nil {
			t.Fatalf("Add: %v", err)
		}
	}
	return reg
}

func TestWithNoDaemonListeningTheCommandStillRuns(t *testing.T) {
	var ran []string
	reg := operatorReg(t, &ran)
	forwardDaemonOwnedCommands(reg, testRuntime(t), "inst", func(context.Context, string, []string) (string, bool, error) {
		return "", false, nil
	}, false)

	out, err := dispatchText(context.Background(), reg, []string{"session", "close", "--name", "main"})
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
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
	forwardDaemonOwnedCommands(reg, testRuntime(t), "inst", func(context.Context, string, []string) (string, bool, error) {
		return "", false, nil
	}, false)

	if out, err := dispatchText(context.Background(), reg, []string{"approve", "list"}); err != nil || out != "local approve list" {
		t.Fatalf("out = %q err = %v, want the other approve verbs to still fall back", out, err)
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
	if err := reg.Add(mustCmd(contracts.New("session", "create").
		Param("name", "session name", true).
		ValueParam("model", "model id", false).
		Do(func(context.Context, contracts.Input) (contracts.Result, error) { return contracts.Result{}, nil }))); err != nil {
		t.Fatalf("Add: %v", err)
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
