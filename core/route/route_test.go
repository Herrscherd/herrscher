package route

import (
	"slices"
	"testing"
)

func TestResolve(t *testing.T) {
	terminal := func(family string) bool { return family == "family-one" || family == "family-two" }
	cases := []struct {
		cmd  string
		args []string
		want Target
	}{
		{"setup", nil, TargetManage},
		{"plugin", []string{"list"}, TargetManage},
		{"install", nil, TargetManage},
		{"bridge", nil, TargetStart},
		{"plugin-host", nil, TargetStart},
		{"worktree", []string{"create"}, TargetWorktreeFacade},
		{"worktree", []string{"pre-existing"}, TargetWorktreeFacade},
		{"worktree", []string{"list"}, TargetVerb},
		{"worktree", nil, TargetVerb},
		{"attach", nil, TargetVerb},
		{"session", nil, TargetVerb},
		{"proxy", nil, TargetVerb},
		{"family-one", nil, TargetTerminal},
		{"unknown-verb", nil, TargetForwarded},
		{"", nil, TargetForwarded},
	}
	for _, tc := range cases {
		if got := Resolve(tc.cmd, tc.args, terminal); got != tc.want {
			t.Errorf("Resolve(%q, %q) = %s, want %s", tc.cmd, tc.args, got, tc.want)
		}
	}
}

func TestEveryNameIsRoutedToItsOwnTarget(t *testing.T) {
	none := func(string) bool { return false }
	for _, name := range ManageNames() {
		if got := Resolve(name, nil, none); got != TargetManage {
			t.Errorf("manage name %q resolves to %s", name, got)
		}
	}
	for _, name := range StartNames() {
		if got := Resolve(name, nil, none); got != TargetStart {
			t.Errorf("start name %q resolves to %s", name, got)
		}
	}
	for _, name := range VerbNames() {
		if got := Resolve(name, nil, none); got != TargetVerb && got != TargetWorktreeFacade {
			t.Errorf("verb name %q resolves to %s", name, got)
		}
	}
	for _, sub := range WorktreeFacades() {
		if got := Resolve("worktree", []string{sub}, none); got != TargetWorktreeFacade {
			t.Errorf("worktree %q resolves to %s, want the facade", sub, got)
		}
	}
}

func TestNameListsAreCopies(t *testing.T) {
	names := ManageNames()
	names[0] = "changed"
	if !slices.Contains(ManageNames(), "setup") {
		t.Fatal("ManageNames returned the package list, not a copy")
	}
}

func TestTargetString(t *testing.T) {
	want := map[Target]string{
		TargetManage: "manage", TargetStart: "start", TargetWorktreeFacade: "worktree-facade",
		TargetVerb: "verb", TargetTerminal: "terminal", TargetForwarded: "forwarded",
	}
	for target, name := range want {
		if target.String() != name {
			t.Errorf("Target(%d).String() = %q, want %q", target, target.String(), name)
		}
	}
}
