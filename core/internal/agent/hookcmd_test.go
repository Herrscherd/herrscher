package agent

import (
	"strings"
	"testing"
)

func TestIsInstalledApprovalCommandMatchesOnlyTheHerrscherVerbWords(t *testing.T) {
	cases := map[string]bool{
		`'/bin/herrscher' approve hook`:               true,
		`'/bin/herrscher' approve hook --rtk`:         true,
		`/usr/local/bin/herrscher approve hook`:       false,
		`/bin/herrscher approve hook`:                 true,
		`'/usr/bin/lint' approve hook`:                false,
		`'/opt/herrscher-lint/tool' approve hook`:     false,
		`'/usr/bin/herrscher-lint' approve hook`:      false,
		`'/bin/herrscher' approve hook --debug`:       false,
		`'/bin/herrscher' approve hook --rtk --debug`: false,
		`'/bin/herrscher' approve`:                    false,
		`'/bin/herrscher' approve hooks`:              false,
		`echo '/bin/herrscher' approve hook`:          false,
		`'/bin/herrscher' approve hook; rm -rf x`:     false,
		`'/bin/my approve hook'`:                      false,
		`'/bin/herrscher approve hook`:                false,
		``:                                            false,
	}
	for command, want := range cases {
		if got := isInstalledApprovalCommand(command, "/bin/herrscher"); got != want {
			t.Errorf("isInstalledApprovalCommand(%q) = %v, want %v", command, got, want)
		}
	}
}

func TestInjectApprovalHookKeepsANeighbouringHookThatNamesTheVerb(t *testing.T) {
	prior := []byte(`{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"'/usr/bin/lint' approve hook"}]}]}}`)
	out, err := injectApprovalHook(prior, "/bin/herrscher", true)
	if err != nil {
		t.Fatalf("injectApprovalHook: %v", err)
	}
	if !strings.Contains(string(out), "'/usr/bin/lint' approve hook") {
		t.Fatalf("the neighbouring hook was dropped: %s", out)
	}
	if n := strings.Count(string(out), "approve hook"); n != 2 {
		t.Fatalf("%d approve hook commands, want the neighbour and ours: %s", n, out)
	}
}

func TestShellWordsReadsEachQuotingForm(t *testing.T) {
	cases := map[string][]string{
		`'/bin/herrscher' approve hook`:      {"/bin/herrscher", "approve", "hook"},
		`"/bin/herrscher" approve hook`:      {"/bin/herrscher", "approve", "hook"},
		`"/opt/it's/herrscher" approve hook`: {"/opt/it's/herrscher", "approve", "hook"},
		`/bin/herrscher approve\ hook`:       {"/bin/herrscher", "approve hook"},
		`/bin/herrscher approve h\ ook`:      {"/bin/herrscher", "approve", "h ook"},
		`'/bin/her'\''scher' approve hook`:   {"/bin/her'scher", "approve", "hook"},
		`"/bin/a \"b\" \\c" approve hook`:    {"/bin/a \"b\" \\c", "approve", "hook"},
		`"a\nb"`:                             {`a\nb`},
		`"x" "" y`:                           {"x", "", "y"},
	}
	for in, want := range cases {
		got, ok := shellWords(in)
		if !ok || strings.Join(got, "\x00") != strings.Join(want, "\x00") {
			t.Errorf("shellWords(%s) = %q, %v; want %q", in, got, ok, want)
		}
	}
}

func TestShellWordsRefusesWhatItCannotReadStatically(t *testing.T) {
	for _, in := range []string{`"unclosed`, `'unclosed`, `"$HOME/herrscher" approve hook`, "`id` approve hook", `"` + "`id`" + `"`, `trailing\`, `"ends\`} {
		if words, ok := shellWords(in); ok {
			t.Errorf("shellWords(%s) = %q, want refused", in, words)
		}
	}
}

func TestIsInstalledApprovalCommandMatchesTheInstalledPathWithQuotes(t *testing.T) {
	if !isInstalledApprovalCommand(`'/opt/it'\''s/herrscher' approve hook`, "/opt/it's/herrscher") {
		t.Fatal("the quoted installed path is not recognised")
	}
}

func TestIsInstalledApprovalCommandRecognisesTheDoubleQuotedForm(t *testing.T) {
	cases := map[string]bool{
		`"/bin/herrscher" approve hook`:           true,
		`"/bin/herrscher" approve "hook" "--rtk"`: true,
		`"$HOME/herrscher" approve hook`:          false,
		`echo "/bin/herrscher" approve hook`:      false,
		`"/bin/herrscher approve hook"`:           false,
	}
	for command, want := range cases {
		if got := isInstalledApprovalCommand(command, "/bin/herrscher"); got != want {
			t.Errorf("isInstalledApprovalCommand(%s) = %v, want %v", command, got, want)
		}
	}
}

func TestInjectApprovalHookKeepsANeighbouringHookWithTheSameVerbs(t *testing.T) {
	prior := []byte(`{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"'/usr/bin/lint' approve hook"}]}]}}`)
	out, err := injectApprovalHook(prior, "/bin/herrscher", false)
	if err != nil {
		t.Fatalf("injectApprovalHook: %v", err)
	}
	if !strings.Contains(string(out), "/usr/bin/lint") {
		t.Fatalf("the neighbouring hook was dropped:\n%s", out)
	}
}

func TestIsApprovalHookCommandRecognisesEveryHerrscherInstallPath(t *testing.T) {
	cases := map[string]bool{
		`'/old/herrscher' approve hook`:           true,
		`'/old/herrscher' approve hook --rtk`:     true,
		`'C:\tools\herrscher.exe' approve hook`:   true,
		`/usr/local/bin/herrscher approve hook`:   true,
		`'/usr/bin/herrscher-lint' approve hook`:  false,
		`'/opt/herrscher-lint/tool' approve hook`: false,
		`'/usr/bin/lint' approve hook`:            false,
		`'/old/herrscher' approve hook --debug`:   false,
		`echo '/old/herrscher' approve hook`:      false,
		`'/old/herrscher' approve hook; rm -rf x`: false,
	}
	for command, want := range cases {
		if got := isApprovalHookCommand(command); got != want {
			t.Errorf("isApprovalHookCommand(%s) = %v, want %v", command, got, want)
		}
	}
}

func TestInjectApprovalHookReplacesAHerrscherInstalledElsewhere(t *testing.T) {
	prior := []byte(`{"hooks":{"PreToolUse":[{"matcher":"Bash","hooks":[{"type":"command","command":"'/old/herrscher' approve hook"}]}]}}`)
	out, err := injectApprovalHook(prior, "/bin/herrscher", false)
	if err != nil {
		t.Fatalf("injectApprovalHook: %v", err)
	}
	if strings.Contains(string(out), "/old/herrscher") {
		t.Fatalf("the hook of a herrscher installed elsewhere survived:\n%s", out)
	}
	if strings.Count(string(out), "approve hook") != 1 || !strings.Contains(string(out), "'/bin/herrscher' approve hook") {
		t.Fatalf("want exactly the current hook:\n%s", out)
	}
}
