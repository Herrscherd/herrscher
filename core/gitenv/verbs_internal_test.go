package gitenv

import (
	"slices"
	"testing"
)

func TestEveryVerbHerrscherRunsIsKnown(t *testing.T) {
	for _, verb := range []string{
		"config", "diff", "for-each-ref", "ls-files", "merge", "remote", "rev-parse", "show-ref",
		"status", "symbolic-ref", "worktree", "prune", "commit", "checkout", "log", "show",
		"fetch", "push", "ls-remote", "clone", "init", "branch", "version", "archive",
	} {
		if !slices.Contains(knownVerbs(), verb) {
			t.Errorf("herrscher runs %q, which knownVerbs does not list", verb)
		}
	}
}
