package rtk

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGovernedByRuleMatchesAskAndDenyRules(t *testing.T) {
	cases := []struct {
		name    string
		body    string
		command string
		want    bool
	}{
		{"ask exact", `{"permissions":{"ask":["Bash(ls)"]}}`, "ls", true},
		{"ask exact does not match longer", `{"permissions":{"ask":["Bash(ls)"]}}`, "ls -la", false},
		{"deny prefix", `{"permissions":{"deny":["Bash(git log:*)"]}}`, "git log -3", true},
		{"deny prefix matches the bare command", `{"permissions":{"deny":["Bash(git log:*)"]}}`, "git log", true},
		{"deny prefix is word bounded", `{"permissions":{"deny":["Bash(git log:*)"]}}`, "git logger", false},
		{"deny wildcard", `{"permissions":{"deny":["Bash(rg *)"]}}`, "rg foo", true},
		{"deny wildcard needs its word", `{"permissions":{"deny":["Bash(rg *)"]}}`, "rgx", false},
		{"ask on all Bash", `{"permissions":{"ask":["Bash"]}}`, "anything", true},
		{"allow does not govern", `{"permissions":{"allow":["Bash(git status)"]}}`, "git status", false},
		{"other tools do not govern", `{"permissions":{"ask":["Read(ls)"]}}`, "ls", false},
		{"unparseable settings refuse", `{not json`, "ls", true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := writeSettings(t, tc.body)
			if got := GovernedByRule(tc.command, path); got != tc.want {
				t.Fatalf("GovernedByRule(%q) = %v, want %v", tc.command, got, tc.want)
			}
		})
	}
}

func TestGovernedByRuleIsFalseWithoutFiles(t *testing.T) {
	if GovernedByRule("ls", filepath.Join(t.TempDir(), "absent.json")) {
		t.Fatal("a missing settings file governed the command")
	}
}

func TestGovernedByRuleReadsEveryPath(t *testing.T) {
	quiet := writeSettings(t, `{"permissions":{"allow":["Bash"]}}`)
	denying := writeSettings(t, `{"permissions":{"deny":["Bash(ls)"]}}`)
	if !GovernedByRule("ls", quiet, denying) {
		t.Fatal("a deny rule in a later file was not seen")
	}
	if GovernedByRule("ls", quiet, filepath.Join(t.TempDir(), "absent.json")) {
		t.Fatal("no rule anywhere governed the command")
	}
}

func TestGovernedByRuleReadsTheSettingsThroughTheirPaths(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".claude"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".claude", "settings.local.json"), []byte(`{"permissions":{"ask":["Bash(ls)"]}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if !GovernedByRule("ls", SettingsPaths(dir, t.TempDir())...) {
		t.Fatal("the project's settings.local.json did not govern the command")
	}
}
