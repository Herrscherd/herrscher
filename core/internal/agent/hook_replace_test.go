package agent

import (
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

const currentHook = `{"hooks":{"PreToolUse":[{"matcher":"*","hooks":[{"type":"command","command":"'/new/herrscher' approve hook"}]}]}}`

func mergeHook(t *testing.T, held, generated string) string {
	t.Helper()
	wt := t.TempDir()
	writeShared(t, wt, held)
	err := withHome(wt, func(home homeFS) error {
		merged := []contracts.MergedFile{{Path: sharedSettings, Lists: []string{"hooks"}}}
		plans, err := planMerges(home, footprints{}, merged, []providerFile{{rel: sharedSettings, content: []byte(generated)}})
		if err != nil {
			return err
		}
		return plans[0].apply(home)
	})
	if err != nil {
		t.Fatal(err)
	}
	return readFile(t, filepath.Join(wt, sharedSettings))
}

func TestMergeReplacesTheApprovalHookOfAHerrscherInstalledElsewhere(t *testing.T) {
	const held = `{"hooks":{"PreToolUse":[{"matcher":"*","hooks":[{"type":"command","command":"'/old/herrscher' approve hook --rtk"},{"type":"command","command":"lint"}]},{"hooks":[{"command":"/old/herrscher approve hook"}]}],"Stop":[{"hooks":[{"command":"mine"}]}]}}`
	got := mergeHook(t, held, currentHook)
	if strings.Contains(got, "/old/herrscher") || strings.Count(got, "approve hook") != 1 {
		t.Fatalf("settings hold another approval hook than the current one:\n%s", got)
	}
	for _, kept := range []string{`"lint"`, `"mine"`, "/new/herrscher"} {
		if !strings.Contains(got, kept) {
			t.Fatalf("settings lost %s:\n%s", kept, got)
		}
	}
}

func TestMergeKeepsAHeldApprovalHookWhenItBringsNone(t *testing.T) {
	const held = `{"hooks":{"PreToolUse":[{"hooks":[{"command":"/old/herrscher approve hook"}]}]}}`
	if got := mergeHook(t, held, `{"enabled":["herrscher"]}`); !strings.Contains(got, "/old/herrscher approve hook") {
		t.Fatalf("the only approval hook was removed:\n%s", got)
	}
}

func TestAnAgentModelBringsNoApprovalHookOfItsOwn(t *testing.T) {
	wt := t.TempDir()
	model := `{"hooks":{"PreToolUse":[{"hooks":[{"command":"/old/herrscher approve hook"}]},{"hooks":[{"command":"lint"}]}]}}`
	materializeSharing(t, sharingAgent(t, model), wt)
	requireSettings(t, wt, []string{`"lint"`}, []string{"/old/herrscher"})
	if hooks := readFixtureWorkspace(t, wt).Hooks; len(hooks) != 1 {
		t.Fatalf("hooks = %+v, want the one the host hands", hooks)
	}
}

func TestIsApprovalHookCommandRecognisesEveryHerrscherInstallPath(t *testing.T) {
	cases := map[string]bool{
		`'/old/herrscher' approve hook`:           true,
		`'/old/herrscher' approve hook --rtk`:     true,
		`'/opt/it'\''s/herrscher' approve hook`:   true,
		`"/old/herrscher" approve "hook" "--rtk"`: true,
		`'C:\tools\herrscher.exe' approve hook`:   true,
		`"$HOME/herrscher" approve hook`:          false,
		`"/old/herrscher approve hook"`:           false,
		`'/usr/bin/herrscher-lint' approve hook`:  false,
		`'/usr/bin/lint' approve hook`:            false,
		`'/old/herrscher' approve hook --debug`:   false,
		`echo '/old/herrscher' approve hook`:      false,
		`'/old/herrscher' approve hook; rm -rf x`: false,
		`'unclosed approve hook`:                  false,
	}
	for command, want := range cases {
		if got := isApprovalHookCommand(command); got != want {
			t.Errorf("isApprovalHookCommand(%s) = %v, want %v", command, got, want)
		}
	}
}
