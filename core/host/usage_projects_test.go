package host

import (
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/usage"
)

func TestCountProjectsFillsEachAccountFromTheStateCounts(t *testing.T) {
	source := &usageSource{projectCounts: func() []contracts.AccountProjects {
		return []contracts.AccountProjects{
			{Vendor: "claude", Account: "work", ProjectCount: 2},
			{Vendor: "claude", ProjectCount: 1},
		}
	}}
	limits := []usage.AccountLimits{
		{Vendor: "claude", Account: "work"},
		{Vendor: "claude"},
		{Vendor: "codex", Account: "home"},
	}
	source.countProjects(limits)
	want := []int{2, 1, 0}
	for index, account := range limits {
		if account.ProjectCount != want[index] {
			t.Fatalf("account %d ProjectCount = %d, want %d", index, account.ProjectCount, want[index])
		}
	}
}
