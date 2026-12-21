package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func TestForgeLeavesMountWithTheirDeclaredFacts(t *testing.T) {
	reg := productionRegistry(t)
	texts, err := clitext.LoadHostTexts()
	if err != nil {
		t.Fatal(err)
	}
	for _, words := range [][]string{
		{"session", "pr", "approve"},
		{"session", "pr", "checks"},
		{"session", "pr", "comment-line"},
		{"session", "pr", "comments"},
		{"session", "pr", "merge"},
		{"session", "pr", "open"},
		{"session", "pr", "ready"},
		{"session", "pr", "reply"},
		{"session", "pr", "request-changes"},
		{"session", "pr", "resolve"},
		{"session", "pr", "show"},
		{"session", "pr", "status"},
		{"session", "issue", "comment"},
		{"session", "issue", "list"},
		{"session", "issue", "open"},
		{"session", "issue", "show"},
	} {
		assertForgeLeafFacts(t, reg, texts, words)
	}
}

func assertForgeLeafFacts(t *testing.T, reg *cli.Registry, texts clitext.HostTexts, words []string) {
	t.Helper()
	facts, ok := reg.Index().Mounted(words)
	if !ok {
		t.Fatalf("%v is not mounted", words)
	}
	if facts.Daemon != contracts.DaemonIfRunning {
		t.Fatalf("%v runs with daemon %v, want the daemon if it runs", words, facts.Daemon)
	}
	if facts.Bound != sessionPRForgeLimit {
		t.Fatalf("%v is bounded by %v, want %v", words, facts.Bound, sessionPRForgeLimit)
	}
	if !facts.Announced {
		t.Fatalf("%v is not announced, want announced by default", words)
	}
	if facts.StateLocked || facts.Self || facts.Plugins {
		t.Fatalf("%v carries a flag it does not declare: locked=%v self=%v plugins=%v", words, facts.StateLocked, facts.Self, facts.Plugins)
	}
	if missing := texts.Untexted(clitext.CommandHelpKey(words)); len(missing) != 0 {
		t.Fatalf("%v has no help text in %v", words, missing)
	}
	if facts.SessionParam != paramName {
		t.Fatalf("%v names its session by %q, want %q", words, facts.SessionParam, paramName)
	}
}
