package sessionforge

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/forge"
)

type mentionForge struct {
	forge.Forge

	issue   forge.Issue
	pull    forge.PullRequest
	checks  []forge.Check
	failure error
}

func (f mentionForge) Issue(context.Context, forge.IssueRef) (forge.Issue, error) {
	return f.issue, f.failure
}

func (f mentionForge) PullRequest(context.Context, forge.PullRequestRef, forge.Revision) (forge.PullRequest, error) {
	return f.pull, f.failure
}

func (f mentionForge) Checks(context.Context, forge.RepoRef, forge.CommitSHA, forge.PageRequest) (forge.Page[forge.Check], error) {
	return forge.Page[forge.Check]{Items: f.checks}, nil
}

func mentionRepo(t *testing.T) forge.RepoRef {
	t.Helper()
	repo, err := forge.ParseRepoRef("forge.example/herrscherd/herrscher")
	if err != nil {
		t.Fatal(err)
	}
	return repo
}

func TestMentionsInReadsTheNumbersWithWhatPrecedesThem(t *testing.T) {
	cases := []struct {
		name string
		text string
		want []Mention
	}{
		{name: "bare number", text: "voir #28", want: []Mention{{Number: 28}}},
		{name: "number of another place", text: "(neublox#12)", want: []Mention{{Place: "neublox", Number: 12}}},
		{name: "accented place", text: "dépôt#28", want: []Mention{{Place: "dépôt", Number: 28}}},
		{name: "number glued to a word is not read", text: "x#3y", want: nil},
		{name: "number followed by a dash is not read", text: "#3-4", want: nil},
		{name: "zero is not a number", text: "#0", want: nil},
		{name: "doubled hash is not read", text: "##4", want: nil},
		{name: "second number of a chain is not read", text: "a#1#2", want: []Mention{{Place: "a", Number: 1}}},
		{name: "each item once, in order", text: "#1, a#1, #2 et #1", want: []Mention{{Number: 1}, {Place: "a", Number: 1}, {Number: 2}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := MentionsIn(tc.text); !slices.Equal(got, tc.want) {
				t.Fatalf("MentionsIn(%q) = %v, want %v", tc.text, got, tc.want)
			}
		})
	}
}

func TestMentionsInStopsAtTheLimit(t *testing.T) {
	text := "#1 #2 #3 #4 #5 #6 #7 #8"
	if got := MentionsIn(text); len(got) != mentionLimit {
		t.Fatalf("got %d mentions, want %d: %v", len(got), mentionLimit, got)
	}
}

func TestDistinctFactsKeepsTheFirstReadingOfAnItemWrittenTwoWays(t *testing.T) {
	first := &contracts.TurnMention{Repo: "forge/a", Number: 1, Title: "first"}
	other := &contracts.TurnMention{Repo: "forge/b", Number: 1}
	got := distinctFacts([]*contracts.TurnMention{first, nil, {Repo: "forge/a", Number: 1, Title: "again"}, other})
	if len(got) != 2 || got[0].Title != "first" || got[1].Repo != "forge/b" {
		t.Fatalf("facts = %+v, want the first reading of each item", got)
	}
}

func TestMentionOfReadsAnOpenPullRequestWithItsChecks(t *testing.T) {
	repo := mentionRepo(t)
	fake := mentionForge{
		issue:  forge.Issue{IsPullRequest: true, Body: "corps"},
		pull:   forge.PullRequest{Title: "Ajoute le lien", State: contracts.PullRequestOpen},
		checks: []forge.Check{{Name: "ci", Status: forge.CheckCompleted, Conclusion: forge.ConclusionFailure}, {Name: "lint", Status: forge.CheckCompleted, Conclusion: forge.ConclusionSuccess}},
	}
	fact, ok := origin{forge: fake, repo: repo}.mentionOf(context.Background(), 5)
	if !ok {
		t.Fatal("an open pull request was not read")
	}
	if fact.Kind != contracts.MentionPullRequest || fact.State != contracts.MentionOpen || fact.Title != "Ajoute le lien" || fact.Body != "corps" {
		t.Fatalf("pull request fact = %+v", fact)
	}
	if len(fact.Checks) != 2 || fact.Checks[0].State != contracts.MentionCheckFailed || fact.Checks[1].State != contracts.MentionCheckPassed {
		t.Fatalf("checks = %+v, want ci failed then lint passed", fact.Checks)
	}
}

func TestMentionOfReadsNoChecksOfAClosedPullRequest(t *testing.T) {
	fake := mentionForge{
		issue:  forge.Issue{IsPullRequest: true},
		pull:   forge.PullRequest{Title: "Ancien", State: contracts.PullRequestMerged},
		checks: []forge.Check{{Name: "ci", Status: forge.CheckCompleted, Conclusion: forge.ConclusionFailure}},
	}
	fact, ok := origin{forge: fake, repo: mentionRepo(t)}.mentionOf(context.Background(), 6)
	if !ok || fact.State != contracts.MentionMerged || fact.Checks != nil {
		t.Fatalf("merged pull request fact = %+v, ok %t, want merged without checks", fact, ok)
	}
}

func TestMentionOfReadsAClosedIssueWithItsBody(t *testing.T) {
	fake := mentionForge{issue: forge.Issue{Title: "Bug", Body: "corps", State: forge.IssueClosed}}
	fact, ok := origin{forge: fake, repo: mentionRepo(t)}.mentionOf(context.Background(), 9)
	if !ok || fact.Kind != contracts.MentionIssue || fact.State != contracts.MentionClosed || fact.Body != "corps" {
		t.Fatalf("issue fact = %+v, ok %t", fact, ok)
	}
}

func TestMentionOfClipsTheBodyToItsBound(t *testing.T) {
	fake := mentionForge{issue: forge.Issue{Body: strings.Repeat("a", mentionBodyBytes+10), State: forge.IssueOpen}}
	fact, ok := origin{forge: fake, repo: mentionRepo(t)}.mentionOf(context.Background(), 9)
	if !ok || len(fact.Body) != mentionBodyBytes {
		t.Fatalf("body of %d bytes, want %d", len(fact.Body), mentionBodyBytes)
	}
}

func TestMentionOfDropsAnItemTheForgeCannotRead(t *testing.T) {
	fake := mentionForge{failure: errors.New("unreachable")}
	if _, ok := (origin{forge: fake, repo: mentionRepo(t)}).mentionOf(context.Background(), 9); ok {
		t.Fatal("an unreadable item was reported as a mention")
	}
}
