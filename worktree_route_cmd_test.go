package main

import (
	"context"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/host"
)

func TestWorktreeRouteRunsOnlyTheChosenHandler(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want string
	}{
		{name: "no subcommand", args: nil, want: "registry"},
		{name: "list stays with the registry", args: []string{"list"}, want: "registry"},
		{name: "branches stays with the registry", args: []string{"branches"}, want: "registry"},
		{name: "create goes to the facade", args: []string{"create"}, want: "facade"},
		{name: "remove goes to the facade", args: []string{"remove"}, want: "facade"},
		{name: "move goes to the facade", args: []string{"move"}, want: "facade"},
		{name: "materialize goes to the facade", args: []string{"materialize"}, want: "facade"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var ran []string
			err := routeWorktree(tc.args,
				func() error { ran = append(ran, "facade"); return nil },
				func() error { ran = append(ran, "registry"); return nil },
			)
			if err != nil {
				t.Fatal(err)
			}
			if len(ran) != 1 || ran[0] != tc.want {
				t.Fatalf("routeWorktree(%q) ran %v, want only %s", tc.args, ran, tc.want)
			}
		})
	}
}

func TestRunWorktreeCommandRoutes(t *testing.T) {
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
	hostMessages := host.NewMessages()

	createErr := runWorktreeCommand(ctx, layout, messages, hostMessages, []string{"create"})
	if createErr == nil || !strings.Contains(createErr.Error(), facadeRefusal) {
		t.Fatalf("create: got %v, want the facade refusal %q", createErr, facadeRefusal)
	}

	listErr := runWorktreeCommand(ctx, layout, messages, hostMessages, []string{"list"})
	if listErr != nil && strings.Contains(listErr.Error(), facadeRefusal) {
		t.Fatalf("list reached the facade: %v", listErr)
	}
}
