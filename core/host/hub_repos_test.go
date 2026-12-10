package host

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/forge"
)

func TestReposListsOnlyTheRepositoriesAConnectionCovers(t *testing.T) {
	folders := []string{"herrscherd/herrscher", "Herrscherd/Docs"}
	repos := []forge.Repo{
		{FullName: "herrscherd/herrscher"},
		{FullName: "herrscherd/docs"},
		{FullName: "herrscherd/secret"},
		{FullName: "someone/else"},
	}
	got := coveredRepos(folders, repos)
	if len(got) != 2 || got[0].FullName != "herrscherd/herrscher" || got[1].FullName != "herrscherd/docs" {
		t.Fatalf("coveredRepos = %v, want only the two covered repositories", got)
	}
}

func TestReposOfAConnectionWithNoFolderListNothing(t *testing.T) {
	got := coveredRepos(nil, []forge.Repo{{FullName: "herrscherd/herrscher"}})
	if len(got) != 0 {
		t.Fatalf("coveredRepos with no folders = %v, want none", got)
	}
}
