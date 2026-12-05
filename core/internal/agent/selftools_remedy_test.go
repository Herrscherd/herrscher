package agent

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestTheRemedyOfAHandEditRestoresTheRegistryServersAndTheSelfTools(t *testing.T) {
	wt := gitRepo(t)
	a := profiledAgent(t, "")
	if err := a.Materialize(t.Context(), wt); err != nil {
		t.Fatal(err)
	}
	mine := filepath.Join(wt, claudeMCPFile)
	writeFile(t, mine, `{"mcpServers":{"mine":{"command":"mine-bin"}}}`)
	if _, refused := errors.AsType[*HandEditedError](MaterializeSelfTools(t.Context(), wt, selfToolsBin)); !refused {
		t.Fatal("the hand edit was not refused at launch")
	}
	if err := os.Remove(mine); err != nil {
		t.Fatal(err)
	}
	if err := a.Materialize(t.Context(), wt); err != nil {
		t.Fatalf("generation after the remedy: %v", err)
	}
	if err := MaterializeSelfTools(t.Context(), wt, selfToolsBin); err != nil {
		t.Fatalf("launch after the remedy: %v", err)
	}
	servers := objectField(t, readJSON(t, mine), "mcpServers")
	for _, name := range []string{"alpha", "beta", "gamma", SelfToolsServer} {
		if _, ok := servers[name]; !ok {
			t.Fatalf("after the remedy %s has no %s entry: %v", claudeMCPFile, name, servers)
		}
	}
	if _, kept := servers["mine"]; kept {
		t.Fatalf("the hand edit survived the remedy: %v", servers)
	}
}
