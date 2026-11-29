package rtk

import (
	"slices"
	"testing"
)

func TestPlanForCondensesTheListedCommands(t *testing.T) {
	cases := map[string]string{
		"rg foo":                     "rg",
		"rg --pretty foo":            "rg",
		"grep -r foo .":              "grep",
		"find . -name x":             "find",
		"git status --porcelain -b":  "git-status",
		"git log --oneline -3":       "git-log",
		"git diff --no-patch --stat": "git-diff",
	}
	for command, want := range cases {
		plan, ok := PlanFor(command)
		if !ok || plan.Filter != want {
			t.Errorf("PlanFor(%q) = %+v, %v; want filter %s", command, plan, ok, want)
		}
	}
}

func TestPlanForKeepsTheArgvAsWritten(t *testing.T) {
	plan, ok := PlanFor("git log -3 --oneline")
	if !ok || !slices.Equal(plan.Argv, []string{"git", "log", "-3", "--oneline"}) {
		t.Fatalf("PlanFor argv = %+v, %v", plan, ok)
	}
}

func TestPlanForRunsUnlistedCommandsAsWritten(t *testing.T) {
	for _, command := range []string{
		"ls -la",
		"cat go.mod",
		"head -3 go.mod",
		"tail -n 5 go.mod",
		"wc -l go.mod",
		"tree -I node_modules",
		"gh pr view 1 --json title",
		"gh run list",
		"git branch -a",
		"git show HEAD",
		"curl -s https://example.com",
		"npm install",
		"rm -rf x",
		"",
		"   ",
	} {
		if plan, ok := PlanFor(command); ok {
			t.Errorf("PlanFor(%q) = %+v, want no condensing", command, plan)
		}
	}
}

func TestPlanForRefusesShellSyntax(t *testing.T) {
	for _, command := range []string{
		"git status && rm -rf x",
		"git status; ls",
		"rg foo | sh",
		"rg `id`",
		"rg $HOME",
		"rg foo > out",
		"rg 'foo bar'",
		"rg \"foo\"",
		"find . -name *.go",
		"git log # note",
		"rg foo\nls",
	} {
		if plan, ok := PlanFor(command); ok {
			t.Errorf("PlanFor(%q) = %+v, want no condensing", command, plan)
		}
	}
}

func TestReadOnlyRefusesEachWritingFlag(t *testing.T) {
	for _, command := range []string{
		"rg --pre cat foo",
		"rg --pre=cat foo",
		"rg --pre-glob *.pdf foo",
		"rg --pre-glob=*.pdf foo",
		"rg --hostname-bin evil foo",
		"rg --hostname-bin=evil foo",
		"find . -exec rm {} ;",
		"find . -execdir rm {} ;",
		"find . -ok rm {} ;",
		"find . -okdir rm {} ;",
		"find . -delete",
		"find . -fprint out",
		"find . -fprint0 out",
		"find . -fprintf out %p",
		"find . -fls out",
		"git log --output=out",
		"git log --output out",
		"git diff --output=out",
		"git diff --output out",
		"git status -c core.pager=evil",
		"git log -C /elsewhere",
		"git log -P",
		"git log --paginate",
		"git diff --ext-diff",
		"git diff --textconv",
		"git diff --exec-path=/evil",
		"git log --show-signature",
		"git diff --show-signature",
	} {
		if plan, ok := PlanFor(command); ok {
			t.Errorf("PlanFor(%q) = %+v, want refused", command, plan)
		}
	}
}

func TestPlanForRefusesAGitCommandItDoesNotCondense(t *testing.T) {
	for _, command := range []string{"git", "git -c core.pager=evil log", "git -C dir status", "git push", "git branch -d x"} {
		if plan, ok := PlanFor(command); ok {
			t.Errorf("PlanFor(%q) = %+v, want no condensing", command, plan)
		}
	}
}
