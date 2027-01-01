package host

import (
	"context"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/connectors"
)

type listingForge struct {
	forge.Forge

	repos []forge.Repo
}

func (f listingForge) Repositories(context.Context, forge.PageRequest) (forge.Page[forge.Repo], error) {
	return forge.Page[forge.Repo]{Items: f.repos}, nil
}

func listedForgeRepo(t *testing.T, repoText string) forge.Repo {
	t.Helper()
	ref, err := forge.ParseRepoRef("forge.example.test/" + repoText)
	if err != nil {
		t.Fatal(err)
	}
	repo, err := forge.NewRepo(ref.Host(), forge.RepoFields{Repo: ref, CloneURL: "https://forge.example.test/" + repoText + ".git", Description: repoText})
	if err != nil {
		t.Fatal(err)
	}
	return repo
}

func connectedHubWithForge(t *testing.T, listed []forge.Repo, folders ...string) *hub {
	t.Helper()
	t.Setenv("PATH", t.TempDir())
	registerOnlyForgePlugin(t, testForgePlugin(listingForge{repos: listed}))
	service, ok := coveringGate(t, folders...).(connectors.Service)
	if !ok {
		t.Fatal("the covering gate is not a connectors.Service")
	}
	h := newTestHub(t, func(needs *hubNeeds) { needs.forges = hostOfService(service) })
	if err := h.st.SetWorkspace(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	return h
}

func TestReposListsOnlyTheForgeRepositoriesTheConnectionCovers(t *testing.T) {
	listed := []forge.Repo{
		listedForgeRepo(t, "herrscherd/herrscher"),
		listedForgeRepo(t, "Herrscherd/Docs"),
		listedForgeRepo(t, "herrscherd/secret"),
		listedForgeRepo(t, "someone/else"),
	}
	h := connectedHubWithForge(t, listed, "herrscherd/herrscher", "herrscherd/docs")

	repos, err := h.Repos(t.Context())
	if err != nil {
		t.Fatalf("Repos err = %v, want none", err)
	}
	var names []string
	for _, repo := range repos {
		names = append(names, strings.ToLower(repo.Name))
	}
	if len(names) != 2 || names[0] != "herrscherd/herrscher" || names[1] != "herrscherd/docs" {
		t.Fatalf("Repos = %v, want only the two covered repositories", names)
	}
}

func TestReposOfAConnectionWithNoFolderListsNoForgeRepository(t *testing.T) {
	listed := []forge.Repo{listedForgeRepo(t, "herrscherd/herrscher")}
	h := connectedHubWithForge(t, listed)

	repos, err := h.Repos(t.Context())
	if err != nil {
		t.Fatalf("Repos err = %v, want none", err)
	}
	if len(repos) != 0 {
		t.Fatalf("Repos = %+v, want no forge repository for a connection with no folder", repos)
	}
}
