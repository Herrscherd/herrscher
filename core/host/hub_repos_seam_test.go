package host

import (
	"context"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/forgeport"
)

type listingForge struct {
	contracts.Forge

	repos []contracts.ForgeRepo
}

func (f listingForge) Repositories(context.Context, contracts.PageRequest) (contracts.Page[contracts.ForgeRepo], error) {
	return contracts.Page[contracts.ForgeRepo]{Items: f.repos}, nil
}

func listedForgeRepo(t *testing.T, repoText string) contracts.ForgeRepo {
	t.Helper()
	ref, err := contracts.ParseRepoRef("github.com/" + repoText)
	if err != nil {
		t.Fatal(err)
	}
	repo, err := contracts.NewForgeRepo(ref.Host(), contracts.ForgeRepoFields{Repo: ref, CloneURL: "https://github.com/" + repoText + ".git", Description: repoText})
	if err != nil {
		t.Fatal(err)
	}
	return repo
}

func connectedHubWithForge(t *testing.T, listed []contracts.ForgeRepo, folders ...string) *hub {
	t.Helper()
	t.Setenv("PATH", t.TempDir())
	registerOnlyForgePlugin(t, githubPlugin(listingForge{repos: listed}))
	h := newTestHub(t)
	if err := h.st.SetWorkspace(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	service, ok := coveringGate(t, folders...).(connectors.Service)
	if !ok {
		t.Fatal("the covering gate is not a connectors.Service")
	}
	h.forges = &connectorHost{families: map[string]*connectorVerbs{
		forgeport.KindGitHub: {service: service},
	}}
	return h
}

func TestReposListsOnlyTheForgeRepositoriesTheConnectionCovers(t *testing.T) {
	listed := []contracts.ForgeRepo{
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
	listed := []contracts.ForgeRepo{listedForgeRepo(t, "herrscherd/herrscher")}
	h := connectedHubWithForge(t, listed)

	repos, err := h.Repos(t.Context())
	if err != nil {
		t.Fatalf("Repos err = %v, want none", err)
	}
	if len(repos) != 0 {
		t.Fatalf("Repos = %+v, want no forge repository for a connection with no folder", repos)
	}
}
