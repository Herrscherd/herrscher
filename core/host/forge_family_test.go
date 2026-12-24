package host

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/projects"
	"github.com/Herrscherd/herrscher/core/internal/state"
)

type fakePullForge struct {
	contracts.Forge

	pulls []contracts.PullRequestSummary
}

func (f *fakePullForge) OpenPullRequests(_ context.Context, _ contracts.ForgeRepoRef, page contracts.PageRequest) (contracts.Page[contracts.PullRequestSummary], error) {
	return forgefake.PageAt([][]contracts.PullRequestSummary{f.pulls}, page.Cursor), nil
}

func forgeFixture(t *testing.T) *state.State {
	t.Helper()
	workspace := t.TempDir()
	repo := filepath.Join(workspace, "work")
	gitIn(t.Context(), t, workspace, "init", "-q", "-b", "main", repo)
	commitFrame(t, repo, "v1\n")
	gitIn(t.Context(), t, repo, "remote", "add", "origin", forgefake.URL)
	st := prState(t, repo, "")
	if err := st.SetWorkspace(workspace); err != nil {
		t.Fatal(err)
	}
	if err := st.AddProject(projects.Project{Name: "work", Repos: []string{"work"}}); err != nil {
		t.Fatal(err)
	}
	return st
}

func forgeRegistry(t *testing.T, st *state.State, client contracts.Forge) *cli.Registry {
	t.Helper()
	registerTestForgeHost(t)
	node, err := forgeFamilyNode(clitext.NewMessages(), fixedLanguage(i18n.English), st, coveringGate(t, prFixtureRepository), prForgeOpener(client))
	if err != nil {
		t.Fatal(err)
	}
	reg := newRegistry(clitext.NewMessages())
	if err := reg.MountNative(node); err != nil {
		t.Fatal(err)
	}
	return reg
}

func runForge(t *testing.T, reg *cli.Registry, verb string, args ...string) (string, error) {
	t.Helper()
	argv := append([]string{nsForge, verb}, args...)
	res, err := reg.Dispatch(WithLocalOperator(t.Context()), argv)
	if err != nil {
		return "", err
	}
	return renderResult(res, reg.WantsJSON(argv))
}

func TestForgeIssuesListsOpenIssuesOfTheProjectRepositoryWithoutASession(t *testing.T) {
	st := forgeFixture(t)
	fake := &fakeIssueForge{pages: [][]contracts.Issue{{issueNumbered(t, 3, "one"), pullRequestNumbered(t, 4)}}}
	reg := forgeRegistry(t, st, fake)

	out, err := runForge(t, reg, verbForgeIssues, "--project=work", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var listing struct {
		Issues []struct {
			Number int `json:"number"`
		} `json:"issues"`
		Truncated bool `json:"truncated"`
	}
	if err := json.Unmarshal([]byte(out), &listing); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if len(listing.Issues) != 1 || listing.Issues[0].Number != 3 || listing.Truncated {
		t.Fatalf("listing = %+v, want only issue 3, not truncated", listing)
	}
	if len(fake.queries) != 1 {
		t.Fatalf("the forge was asked %d times, want one page", len(fake.queries))
	}
}

func TestForgePullsListsOpenPullRequestsThroughTheListingPort(t *testing.T) {
	st := forgeFixture(t)
	head, err := contracts.ParseBranchName("feat")
	if err != nil {
		t.Fatal(err)
	}
	base, err := contracts.ParseBranchName("main")
	if err != nil {
		t.Fatal(err)
	}
	ref, err := contracts.NewPullRequestRef(forgefake.Repo(t), 7)
	if err != nil {
		t.Fatal(err)
	}
	pull, err := contracts.NewPullRequestSummary(ref, "Add", "https://forge.example.test/acme/widget/pull/7", head, base, false, "alice")
	if err != nil {
		t.Fatal(err)
	}
	reg := forgeRegistry(t, st, &fakePullForge{pulls: []contracts.PullRequestSummary{pull}})

	out, err := runForge(t, reg, verbForgePulls, "--project=work", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var listing struct {
		PullRequests []struct {
			Number int    `json:"number"`
			Head   string `json:"head"`
			Base   string `json:"base"`
			Author string `json:"author"`
		} `json:"pullRequests"`
	}
	if err := json.Unmarshal([]byte(out), &listing); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if len(listing.PullRequests) != 1 {
		t.Fatalf("listing = %s, want one pull request", out)
	}
	got := listing.PullRequests[0]
	if got.Number != 7 || got.Head != "feat" || got.Base != "main" || got.Author != "alice" {
		t.Fatalf("pull request = %+v, want #7 feat into main by alice", got)
	}
}

func TestForgePullsRefusesAForgeThatCannotListPullRequests(t *testing.T) {
	st := forgeFixture(t)
	reg := forgeRegistry(t, st, &fakeIssueForge{})

	out, err := runForge(t, reg, verbForgePulls, "--project=work", "--json")
	if err == nil || !strings.Contains(err.Error(), "cannot list pull requests") {
		t.Fatalf("pulls on a forge without the listing port answered %q, %v", out, err)
	}
}
