package state

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/projects"
)

func TestPinningAMemoryProjectRecordsItsIdentifier(t *testing.T) {
	st := newIdentityState(t)
	must(t, st.AddProject(projects.Project{Name: "shop", Repos: []string{"api"}}))
	must(t, st.AddSessionInSlot(Session{Name: "lead", Project: "shop", Repo: "api"}, nil))
	must(t, st.SetProjectPinned("lead", "shop"))
	shop, _ := st.FindProject("shop")
	if got, _ := st.FindSession("lead"); got.MemoryProjectID != shop.ID || got.MemoryProject != "shop" {
		t.Fatalf("pinned lead carries %q in %q, want %q in shop", got.MemoryProjectID, got.MemoryProject, shop.ID)
	}
}
