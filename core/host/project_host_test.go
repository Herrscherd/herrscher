package host

import (
	"context"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestTheMountedProjectVerbsAreDecidedByTheRunningDaemon(t *testing.T) {
	reg := realRegistry(t)
	var sent []string
	forwardDaemonOwnedCommands(reg, testRuntime(t), "inst", func(_ context.Context, _ string, argv []string) (string, bool, error) {
		sent = argv
		return "[]", true, nil
	}, false)
	out, err := dispatchText(context.Background(), reg, []string{"project", "list", "--json"})
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	if out != "[]" {
		t.Fatalf("out = %q, want the daemon to decide", out)
	}
	if got := strings.Join(sent, " "); got != "project list --json" {
		t.Fatalf("argv = %q, want the invocation rebuilt as typed", got)
	}
}

func TestHubCreateForwardsTheRepo(t *testing.T) {
	spec := contracts.CreateSession{Name: "demo", Project: "shop", Repo: "api"}
	if got := createArgs(spec, "", "")["repo"]; got != "api" {
		t.Fatalf("repo arg = %q, want api", got)
	}
	if _, ok := createArgs(contracts.CreateSession{Name: "demo", Project: "shop"}, "", "")["repo"]; ok {
		t.Fatal("an unset repo must not be sent")
	}
}
