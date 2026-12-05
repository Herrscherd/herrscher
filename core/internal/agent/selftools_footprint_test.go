package agent

import (
	"errors"
	"path/filepath"
	"testing"
)

func TestSelfToolsMergeIntoAUserFileWithoutTakingIt(t *testing.T) {
	wt := gitRepo(t)
	writeFile(t, filepath.Join(wt, claudeMCPFile), `{"mcpServers":{"mine":{"command":"mine-bin"}}}`)
	if err := MaterializeSelfTools(t.Context(), wt, selfToolsBin); err != nil {
		t.Fatal(err)
	}
	foreign, ok := errors.AsType[*ForeignFileError](profiledAgent(t, "").Materialize(t.Context(), wt))
	if !ok || foreign.Path != claudeMCPFile {
		t.Fatalf("generation over a user's %s the self tools merged into = %v, want ForeignFileError", claudeMCPFile, foreign)
	}
	servers := objectField(t, readJSON(t, filepath.Join(wt, claudeMCPFile)), "mcpServers")
	if _, kept := servers["mine"]; !kept {
		t.Fatalf("the user's entry was lost by the self tools and the refused generation: %v", servers)
	}
}
