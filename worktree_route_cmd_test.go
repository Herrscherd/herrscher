package main

import "testing"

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

func TestWorktreeRoutesOnlyLifecycleSubcommandsToTheFacade(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want bool
	}{
		{name: "no subcommand", args: nil, want: false},
		{name: "list stays with the registry", args: []string{"list"}, want: false},
		{name: "branches stays with the registry", args: []string{"branches"}, want: false},
		{name: "create goes to the facade", args: []string{"create"}, want: true},
		{name: "remove goes to the facade", args: []string{"remove"}, want: true},
		{name: "move goes to the facade", args: []string{"move"}, want: true},
		{name: "materialize goes to the facade", args: []string{"materialize"}, want: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := worktreeRoutesToFacade(tc.args); got != tc.want {
				t.Fatalf("worktreeRoutesToFacade(%q) = %v, want %v", tc.args, got, tc.want)
			}
		})
	}
}
