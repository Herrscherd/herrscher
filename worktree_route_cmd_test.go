package main

import (
	"context"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/host"
)

func TestWorktreeCommandRoutesFacadeSubcommands(t *testing.T) {
	t.Setenv("HERRSCHER_STATE_DIR", t.TempDir())
	t.Setenv("HOME", t.TempDir())
	layout, err := host.RuntimeAt(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	const facadeRefusal = "--repo and --name are required"
	messages := testMessages()
	hostMessages := clitext.NewMessages()

	createErr := runCommand(ctx, layout, messages, hostMessages, "worktree", []string{"create"})
	if createErr == nil || !strings.Contains(createErr.Error(), facadeRefusal) {
		t.Fatalf("create: got %v, want the facade refusal %q", createErr, facadeRefusal)
	}

	listErr := runCommand(ctx, layout, messages, hostMessages, "worktree", []string{"list"})
	if listErr != nil && strings.Contains(listErr.Error(), facadeRefusal) {
		t.Fatalf("list reached the facade: %v", listErr)
	}
}
