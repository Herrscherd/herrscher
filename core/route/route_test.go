package route

import "testing"

func TestResolve(t *testing.T) {
	terminal := func(family string) bool { return family == "family-one" || family == "family-two" }
	facade := func(sub string) bool { return sub == "create" || sub == "remove" }
	cases := []struct {
		cmd  string
		args []string
		want Target
	}{
		{"setup", nil, TargetManage},
		{"plugin", []string{"list"}, TargetManage},
		{"bridge", nil, TargetStart},
		{"plugin-host", nil, TargetStart},
		{"worktree", []string{"create"}, TargetWorktreeFacade},
		{"worktree", []string{"list"}, TargetVerb},
		{"worktree", nil, TargetVerb},
		{"session", nil, TargetVerb},
		{"proxy", nil, TargetVerb},
		{"family-one", nil, TargetTerminal},
		{"unknown-verb", nil, TargetForwarded},
	}
	for _, tc := range cases {
		if got := Resolve(tc.cmd, tc.args, terminal, facade); got != tc.want {
			t.Errorf("Resolve(%q, %q) = %s, want %s", tc.cmd, tc.args, got, tc.want)
		}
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
