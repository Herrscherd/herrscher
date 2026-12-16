package state

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestProjectCountsByAccountCountsDistinctProjectsPerAccount(t *testing.T) {
	s := &State{Sessions: []Session{
		{Name: "a", Vendor: "claude", Account: "work", MemoryProject: "alpha"},
		{Name: "b", Vendor: "claude", Account: "work", MemoryProject: "alpha"},
		{Name: "c", Vendor: "claude", Account: "work", MemoryProject: "beta"},
		{Name: "d", Vendor: "claude", Account: "", MemoryProject: "alpha"},
		{Name: "e", Vendor: "claude", Account: "work"},
	}}
	got := make(map[contracts.AccountProjects]bool)
	for _, count := range s.ProjectCountsByAccount() {
		got[count] = true
	}
	want := []contracts.AccountProjects{
		{Vendor: "claude", Account: "work", ProjectCount: 2},
		{Vendor: "claude", ProjectCount: 1},
	}
	if len(got) != len(want) {
		t.Fatalf("counts = %+v, want %+v", got, want)
	}
	for _, count := range want {
		if !got[count] {
			t.Fatalf("counts = %+v, missing %+v", got, count)
		}
	}
}

func TestProjectCountsByAccountIsEmptyWithoutProjects(t *testing.T) {
	s := &State{Sessions: []Session{{Name: "a", Vendor: "claude", Account: "work"}}}
	if counts := s.ProjectCountsByAccount(); len(counts) != 0 {
		t.Fatalf("counts = %+v, want none", counts)
	}
}
