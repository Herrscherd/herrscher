package agent

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSelfToolsRefuseToOverwriteAHandEditedFileOfHerrscher(t *testing.T) {
	cases := []struct {
		name   string
		rel    string
		edited string
	}{
		{name: "claude", rel: claudeMCPFile, edited: `{"mcpServers":{"mine":{"command":"mine-bin"}}}`},
		{name: "cursor", rel: cursorMCPFile, edited: `{"mcpServers":{"mine":{"command":"mine-bin"}}}`},
		{name: "codex", rel: codexMCPFile, edited: "[mcp_servers.mine]\ncommand = \"mine-bin\"\n"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wt := gitRepo(t)
			if err := profiledAgent(t, "").Materialize(t.Context(), wt); err != nil {
				t.Fatal(err)
			}
			writeFile(t, filepath.Join(wt, tc.rel), tc.edited)
			err := MaterializeSelfTools(t.Context(), wt, selfToolsBin)
			if hand, ok := errors.AsType[*HandEditedError](err); !ok || hand.Path != tc.rel {
				t.Fatalf("MaterializeSelfTools over a hand-edited %s = %v, want HandEditedError", tc.rel, err)
			}
			if raw, readErr := os.ReadFile(filepath.Join(wt, tc.rel)); readErr != nil || string(raw) != tc.edited {
				t.Fatalf("the hand edit of %s was overwritten by the self tools: %q, %v", tc.rel, raw, readErr)
			}
		})
	}
}

func TestGenerationRefusesAHandEditLeftBeforeItsSelfToolsRun(t *testing.T) {
	wt := gitRepo(t)
	a := profiledAgent(t, "")
	if err := a.Materialize(t.Context(), wt); err != nil {
		t.Fatal(err)
	}
	edited := `{"mcpServers":{"mine":{"command":"mine-bin"}}}`
	writeFile(t, filepath.Join(wt, claudeMCPFile), edited)
	if err := MaterializeSelfTools(t.Context(), wt, selfToolsBin); err == nil {
		t.Fatal("the self tools accepted a hand-edited file of herrscher")
	}
	hand, ok := errors.AsType[*HandEditedError](a.Materialize(t.Context(), wt))
	if !ok || hand.Path != claudeMCPFile {
		t.Fatalf("generation after a hand edit and the self tools = %v, want HandEditedError for %s", hand, claudeMCPFile)
	}
	if raw, readErr := os.ReadFile(filepath.Join(wt, claudeMCPFile)); readErr != nil || string(raw) != edited {
		t.Fatalf("the hand edit was overwritten by the generation: %q, %v", raw, readErr)
	}
}
