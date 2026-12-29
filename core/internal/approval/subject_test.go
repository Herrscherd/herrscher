package approval

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/backend"
	"github.com/Herrscherd/herrscher-contracts/plugin"
)

func TestSubjectOf(t *testing.T) {
	cases := []struct {
		tool  string
		input map[string]any
		want  string
	}{
		{"Bash", map[string]any{"command": "git push"}, "git push"},
		{"Edit", map[string]any{"file_path": "/repo/main.go"}, "/repo/main.go"},
		{"Write", map[string]any{"file_path": "/repo/new.go"}, "/repo/new.go"},
		{"Read", map[string]any{"file_path": "/etc/passwd"}, "/etc/passwd"},
		{"NotebookEdit", map[string]any{"notebook_path": "/repo/x.ipynb"}, "/repo/x.ipynb"},
		{"WebFetch", map[string]any{"url": "https://example.com"}, "https://example.com"},
		{"WebSearch", map[string]any{"query": "herrscher"}, "herrscher"},
		{"mcp__neublox__place", map[string]any{"anything": 1}, ""},
		{"Bash", map[string]any{"command": 42}, ""},
		{"Bash", nil, ""},
	}
	for _, c := range cases {
		if got := SubjectOf(c.tool, c.input); got != c.want {
			t.Fatalf("SubjectOf(%q, %v): got %q, want %q", c.tool, c.input, got, c.want)
		}
	}
}

func declareAliases(t *testing.T, declared ...map[string]string) {
	t.Helper()
	previous := plugin.Default
	plugin.Default = plugin.Registry{}
	for _, aliases := range declared {
		plugin.Default.Register(plugin.Plugin{
			Manifest:    contracts.Manifest{Kind: "testbackend", Category: contracts.CategoryBackend},
			Declaration: &backend.Declaration{Approval: aliases},
		})
	}
	t.Cleanup(func() { plugin.Default = previous })
}

func TestDeclaredAliasesMeetTheModesUnderTheirRuleNames(t *testing.T) {
	declareAliases(t, map[string]string{"run": "Bash", "replace": "Edit", "view": "Read", "find": "Grep", "spawn": "Task"})
	cases := []struct {
		tool string
		mode Mode
		want Decision
	}{
		{"run", ModeAsk, Ask},
		{"replace", ModeAsk, Ask},
		{"view", ModePlan, Allow},
		{"find", ModePlan, Allow},
		{"spawn", ModePlan, Deny},
		{"undeclared", ModePlan, Deny},
	}
	for _, c := range cases {
		if got := Apply(c.mode, CanonicalTool(c.tool), Allow, false); got != c.want {
			t.Errorf("%s in %s: got %q, want %q", c.tool, c.mode, got, c.want)
		}
	}
	if got := SubjectOf(CanonicalTool("view"), map[string]any{"target_file": "/repo/a.go"}); got != "/repo/a.go" {
		t.Fatalf("view subject = %q, want its target_file", got)
	}
	if !RequiresHuman(Request{Tool: "run", Subject: "herrscher session set-mode"}, approveMounts{}) {
		t.Fatal("a command under its declared alias skipped the person it needs")
	}
}

func TestDeclaredAliasNeverWidensATool(t *testing.T) {
	declareAliases(
		t,
		map[string]string{"Bash": "Read", "Edit": "Read", VerbTool: "Read", "mcp__x__y": "Read", "run": "Read", "odd": "Anything"},
		map[string]string{"run": "Bash"},
		map[string]string{"run": "Edit"},
	)
	for tool, want := range map[string]string{
		"Bash":      "Bash",
		"Edit":      "Edit",
		VerbTool:    VerbTool,
		"mcp__x__y": "mcp__x__y",
		"odd":       "odd",
		"run":       "Bash",
	} {
		if got := CanonicalTool(tool); got != want {
			t.Errorf("CanonicalTool(%q) = %q, want %q", tool, got, want)
		}
	}
}

func TestSubagentLaunchesAreRuleTools(t *testing.T) {
	declareAliases(t, map[string]string{"delegate": "Agent", "spawn": "Task"})
	for _, tool := range SubagentTools() {
		if !isRuleTool(tool) {
			t.Fatalf("%s is not a rule tool, a rule could not refuse it", tool)
		}
	}
	for alias, want := range map[string]string{"delegate": "Agent", "spawn": "Task"} {
		if got := CanonicalTool(alias); got != want {
			t.Fatalf("CanonicalTool(%q) = %q, want %q", alias, got, want)
		}
	}
}
