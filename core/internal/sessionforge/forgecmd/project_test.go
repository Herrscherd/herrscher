package forgecmd_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/forge"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/internal/forge/forgefake"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/forgecmd"
	"github.com/Herrscherd/herrscher/core/internal/sessionforge/sessionforgetest"
)

func (f *fakeIssueForge) Connection(context.Context) (forge.Connection, error) {
	return forge.Connection{}, forge.ErrNotConnected
}

type fakePullForge struct {
	forge.Forge

	pulls  []forge.PullRequestSummary
	closed []forge.PullRequestSummary
	asked  []forge.PullRequestQuery
}

func (f *fakePullForge) Connection(context.Context) (forge.Connection, error) {
	return forge.Connection{Login: "Alice"}, nil
}

func (f *fakePullForge) PullRequests(_ context.Context, _ forge.RepoRef, query forge.PullRequestQuery, page forge.PageRequest) (forge.Page[forge.PullRequestSummary], error) {
	f.asked = append(f.asked, query)
	if slices.Contains(query.Listed(), contracts.PullRequestOpen) {
		return forgefake.PageAt([][]forge.PullRequestSummary{f.pulls}, page.Cursor), nil
	}
	return forgefake.PageAt([][]forge.PullRequestSummary{f.closed}, page.Cursor), nil
}

const forgeProject = "work"

var errUnknownProject = errors.New("no such project")

func forgeRegistry(t *testing.T, client forge.Forge) *cli.Registry {
	t.Helper()
	sessionforgetest.RegisterForgeHost(t)
	repo := sessionforgetest.Clone(t)
	needs := commandNeeds(sessionforgetest.Needs(sessionforgetest.State(t, repo, ""), client))
	needs.Clone = func(_ context.Context, project, _ string) (string, error) {
		if project != forgeProject {
			return "", errUnknownProject
		}
		return repo, nil
	}
	node, err := forgecmd.Family(needs)
	if err != nil {
		t.Fatal(err)
	}
	reg := cli.NewRegistry(needs.Messages)
	if err := reg.MountNative(node); err != nil {
		t.Fatal(err)
	}
	return reg
}

func runForge(t *testing.T, reg *cli.Registry, verb string, args ...string) (string, error) {
	t.Helper()
	argv := append([]string{"forge", verb}, args...)
	res, err := reg.Dispatch(operator(t.Context()), argv)
	if err != nil {
		return "", err
	}
	return renderResult(res, reg.WantsJSON(argv))
}

func TestForgeIssuesListsOpenIssuesOfTheProjectRepositoryWithoutASession(t *testing.T) {
	fake := &fakeIssueForge{pages: [][]forge.Issue{{issueNumbered(t, 3, "one"), pullRequestNumbered(t, 4)}}}
	reg := forgeRegistry(t, fake)

	out, err := runForge(t, reg, "issues", "--project=work", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var listing struct {
		Issues []struct {
			Number        int      `json:"number"`
			Assignees     []string `json:"assignees"`
			AssignedToYou *bool    `json:"assignedToYou"`
		} `json:"issues"`
		Truncated  bool `json:"truncated"`
		SentInFull bool `json:"sentInFull"`
	}
	if err := json.Unmarshal([]byte(out), &listing); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if !listing.SentInFull {
		t.Fatalf("listing = %s, want sentInFull when the forge is readable", out)
	}
	if len(listing.Issues) != 1 || listing.Issues[0].Number != 3 || listing.Truncated {
		t.Fatalf("listing = %+v, want only issue 3, not truncated", listing)
	}
	if issue := listing.Issues[0]; issue.Assignees == nil || issue.AssignedToYou != nil {
		t.Errorf("issue = %+v, want an empty assignees list and no assignedToYou without a connected account", issue)
	}
	if len(fake.queries) != 2 || fake.queries[0].State != forge.IssueOpen || fake.queries[1].State != forge.IssueClosed || fake.queries[1].UpdatedSince.IsZero() {
		t.Fatalf("the forge was asked %+v, want the open issues then the closed ones since a date", fake.queries)
	}
}

func TestForgePullsAddsTheRecentlyClosedWithTheirRealState(t *testing.T) {
	merged := pullInState(t, 8, contracts.PullRequestMerged)
	closed := pullInState(t, 9, contracts.PullRequestClosed)
	fake := &fakePullForge{pulls: []forge.PullRequestSummary{pullInState(t, 7, contracts.PullRequestOpen)}, closed: []forge.PullRequestSummary{merged, closed}}
	reg := forgeRegistry(t, fake)

	out, err := runForge(t, reg, "pulls", "--project=work", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var listing struct {
		PullRequests []struct {
			Number int    `json:"number"`
			State  string `json:"state"`
		} `json:"pullRequests"`
		SentInFull bool `json:"sentInFull"`
	}
	if err := json.Unmarshal([]byte(out), &listing); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if !listing.SentInFull {
		t.Fatalf("listing = %s, want sentInFull when the forge is readable", out)
	}
	want := []struct {
		number int
		state  string
	}{{7, "open"}, {8, "merged"}, {9, "closed"}}
	if len(listing.PullRequests) != len(want) {
		t.Fatalf("listing = %s, want open then merged then closed", out)
	}
	for index, pull := range listing.PullRequests {
		if pull.Number != want[index].number || pull.State != want[index].state {
			t.Errorf("pull %d = #%d %s, want #%d %s", index, pull.Number, pull.State, want[index].number, want[index].state)
		}
	}
	if len(fake.asked) != 2 || !slices.Equal(fake.asked[0].Listed(), []contracts.PullRequestState{contracts.PullRequestOpen}) {
		t.Fatalf("the forge was asked %+v, want the open pull requests first", fake.asked)
	}
	if slices.Contains(fake.asked[1].Listed(), contracts.PullRequestOpen) {
		t.Errorf("the closed listing asked for the open pull requests too: %+v", fake.asked[1])
	}
}

func pullInState(t *testing.T, number int, state contracts.PullRequestState) forge.PullRequestSummary {
	t.Helper()
	head, err := forge.ParseBranchName("feat")
	if err != nil {
		t.Fatal(err)
	}
	base, err := forge.ParseBranchName("main")
	if err != nil {
		t.Fatal(err)
	}
	ref, err := forge.NewPullRequestRef(forgefake.Repo(t), number)
	if err != nil {
		t.Fatal(err)
	}
	pull, err := forge.NewPullRequestSummary(forge.PullRequestFields{Ref: ref, State: state, Head: head, Base: base, Checks: contracts.ChecksUnknown})
	if err != nil {
		t.Fatal(err)
	}
	return pull
}

func TestForgePullsListsOpenPullRequestsThroughTheListingPort(t *testing.T) {
	head, err := forge.ParseBranchName("feat")
	if err != nil {
		t.Fatal(err)
	}
	base, err := forge.ParseBranchName("main")
	if err != nil {
		t.Fatal(err)
	}
	ref, err := forge.NewPullRequestRef(forgefake.Repo(t), 7)
	if err != nil {
		t.Fatal(err)
	}
	pull, err := forge.NewPullRequestSummary(forge.PullRequestFields{
		Ref:       ref,
		Title:     "Add",
		URL:       "https://forge.example.test/acme/widget/pull/7",
		State:     contracts.PullRequestOpen,
		Head:      head,
		Base:      base,
		Author:    "bob",
		UpdatedAt: time.Date(2026, time.December, 20, 11, 30, 0, 0, time.FixedZone("", 3600)),
		Labels:    []string{"ui"},
		Assignees: []forge.Actor{{Login: "alice"}},
		Checks:    contracts.ChecksPending,
	})
	if err != nil {
		t.Fatal(err)
	}
	reg := forgeRegistry(t, &fakePullForge{pulls: []forge.PullRequestSummary{pull}})

	out, err := runForge(t, reg, "pulls", "--project=work", "--json")
	if err != nil {
		t.Fatal(err)
	}
	var listing struct {
		PullRequests []struct {
			Number int    `json:"number"`
			Head   string `json:"head"`
			Base   string `json:"base"`
			Author string `json:"author"`

			Checks        string   `json:"checks"`
			Labels        []string `json:"labels"`
			UpdatedAt     string   `json:"updatedAt"`
			Assignees     []string `json:"assignees"`
			AssignedToYou bool     `json:"assignedToYou"`
		} `json:"pullRequests"`
	}
	if err := json.Unmarshal([]byte(out), &listing); err != nil {
		t.Fatalf("output is not JSON: %v\n%s", err, out)
	}
	if len(listing.PullRequests) != 1 {
		t.Fatalf("listing = %s, want one pull request", out)
	}
	got := listing.PullRequests[0]
	if got.Number != 7 || got.Head != "feat" || got.Base != "main" || got.Author != "bob" {
		t.Fatalf("pull request = %+v, want #7 feat into main by bob", got)
	}
	if got.Checks != "pending" || !slices.Equal(got.Labels, []string{"ui"}) || got.UpdatedAt != "2026-12-20T10:30:00Z" {
		t.Errorf("pull request = %+v, want pending checks, the ui label and its date in UTC", got)
	}
	if !slices.Equal(got.Assignees, []string{"alice"}) || !got.AssignedToYou {
		t.Errorf("pull request = %+v, want it assigned to the connected account", got)
	}
}

func TestForgePullsRefusesAForgeThatCannotListPullRequests(t *testing.T) {
	reg := forgeRegistry(t, &fakeIssueForge{})

	out, err := runForge(t, reg, "pulls", "--project=work", "--json")
	if err == nil || !strings.Contains(err.Error(), "cannot list pull requests") {
		t.Fatalf("pulls on a forge without the listing port answered %q, %v", out, err)
	}
}
