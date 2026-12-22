package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/authz"
	"github.com/Herrscherd/herrscher/core/internal/manager"
)

func sessionReadPaths() []string {
	return []string{"info", "overview", "scrollback", "context", "accounts", "list", "who", "log", "history", "get-mode"}
}

func mountSessionReads(t *testing.T, src sessionReadSource) *cli.Registry {
	t.Helper()
	reads, err := sessionReadCommands(src)
	if err != nil {
		t.Fatal(err)
	}
	managerReads, err := (&manager.Handler{}).SessionReadLeaves()
	if err != nil {
		t.Fatal(err)
	}
	reg := cli.NewRegistry(clitext.NewMessages())
	if err := mountSessionFamily(reg, append(reads, managerReads...)...); err != nil {
		t.Fatal(err)
	}
	return reg
}

func TestSessionReadLeavesKeepTheirPerLeafFacts(t *testing.T) {
	reg := mountSessionReads(t, sessionReadSource{store: authzState(t, nil, nil)})
	for _, leaf := range sessionReadPaths() {
		facts, ok := reg.Index().Mounted([]string{"session", leaf})
		if !ok {
			t.Fatalf("session %s is not mounted in the tree", leaf)
		}
		if facts.Bound != contracts.DefaultBound {
			t.Errorf("session %s: bound %v, want the default %v", leaf, facts.Bound, contracts.DefaultBound)
		}
		if !facts.Announced || facts.Plugins || facts.Self || facts.StateLocked {
			t.Errorf("session %s: announced=%v plugins=%v self=%v state_locked=%v, want announced and none of the others", leaf, facts.Announced, facts.Plugins, facts.Self, facts.StateLocked)
		}
	}
}

func TestSessionReadsAreNoLongerAdmittedByTheAuthzLists(t *testing.T) {
	for _, leaf := range sessionReadPaths() {
		ok, _ := authz.Decide(authz.RequestOf(authz.Verb{Path: []string{"session", leaf}}), authz.Agent())
		if ok {
			t.Errorf("session %s is still admitted to a session by the authz lists, not by its tree node", leaf)
		}
	}
}
