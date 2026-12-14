package state

import (
	"os"
	"path/filepath"
	"testing"
)

func TestAnOldPinnedMemoryRootGainsTheProjectIdentifierOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	old := `{"format":1,"projects":[{"name":"shop","repos":["api"]}],"sessions":[{"name":"lead","project":"shop","repo":"api","memoryProject":"shop","memoryAgent":"ops","projectPinned":true}]}`
	must(t, os.WriteFile(path, []byte(old), 0o600))
	st, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	shop, _ := st.FindProject("shop")
	lead, _ := st.FindSession("lead")
	if lead.MemoryProjectID != shop.ID || shop.ID == "" {
		t.Fatalf("lead's memory root carries %q, want the project identifier %q", lead.MemoryProjectID, shop.ID)
	}
	if lead.MemoryProject != "shop" || lead.MemoryAgent != "ops" || !lead.ProjectPinned {
		t.Fatalf("the memory root changed on migration: %+v", lead)
	}
	reloaded, err := LoadState(path)
	if err != nil {
		t.Fatal(err)
	}
	again, _ := reloaded.FindSession("lead")
	if again.MemoryProjectID != shop.ID {
		t.Fatalf("a reload changed the identifier from %q to %q", shop.ID, again.MemoryProjectID)
	}
}

func TestPinningAMemoryProjectRecordsItsIdentifier(t *testing.T) {
	st := newIdentityState(t)
	must(t, st.AddProject(Project{Name: "shop", Repos: []string{"api"}}))
	must(t, st.AddSession(Session{Name: "lead", Project: "shop", Repo: "api"}))
	must(t, st.SetProjectPinned("lead", "shop"))
	shop, _ := st.FindProject("shop")
	if got, _ := st.FindSession("lead"); got.MemoryProjectID != shop.ID || got.MemoryProject != "shop" {
		t.Fatalf("pinned lead carries %q in %q, want %q in shop", got.MemoryProjectID, got.MemoryProject, shop.ID)
	}
}
