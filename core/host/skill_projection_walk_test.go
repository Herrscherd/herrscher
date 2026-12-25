package host

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/Herrscherd/herrscher/core/declaration"
	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

func TestSkillProjectionSyncMovesNothingWhenTheLibraryCannotBeWalked(t *testing.T) {
	statePath, sessionDir := newProjectionState(t)
	libraryRoot := skillLibraryRoot(statePath)
	createHostLibrarySkill(t, libraryRoot, "web")
	createHostLibrarySkill(t, libraryRoot, "docs")
	live, err := state.ReadState(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := live.SetSkillAgentUse("builder", skilllibrary.Activation{Name: "docs"}, true); err != nil {
		t.Fatal(err)
	}
	sync := SkillProjectionSync(t.Context(), statePath, sessionDir, "lead")
	if _, err := sync(); err != nil {
		t.Fatal(err)
	}
	root := EnsureSkillProjectionRoot(discardLogger(), statePath, "lead")
	intact := projectedSkillFile(t, root)
	edited := filepath.Join(root, declaration.SkillsDirs()[0], "docs", "SKILL.md")
	if err := os.WriteFile(edited, []byte("by hand"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(libraryRoot); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(libraryRoot, []byte("not a library"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := sync(); err == nil {
		t.Fatal("err = nil, want the unwalkable library reported")
	}
	if _, err := os.Stat(intact); err != nil {
		t.Fatalf("intact copy moved while the library could not be walked: %v", err)
	}
	if data, err := os.ReadFile(edited); err != nil || string(data) != "by hand" {
		t.Fatalf("hand-changed copy moved or changed: %q, %v", data, err)
	}
	if _, err := os.Lstat(filepath.Join(skillProjectionBase(statePath), ".kept")); !os.IsNotExist(err) {
		t.Fatalf("a copy was set aside while the library could not be walked, stat err = %v", err)
	}
}
