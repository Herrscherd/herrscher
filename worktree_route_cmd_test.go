package main

import "testing"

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
